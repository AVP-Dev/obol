package accruals

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/avpdev/obol/internal/model"
	"github.com/avpdev/obol/internal/profiles"
)

const (
	TypeBonus      = "bonus"
	TypeTravel     = "travel"
	TypeExtra      = "extra"
	TypeAdjustment = "adjustment"
)

func IsValidType(t string) bool {
	switch t {
	case TypeBonus, TypeTravel, TypeExtra, TypeAdjustment:
		return true
	default:
		return false
	}
}

type ProfileSalaryState struct {
	ProfileID          int64   `json:"profile_id"`
	ProfileName        string  `json:"profile_name"`
	Currency           string  `json:"currency"`
	HasFixedSalary     bool    `json:"has_fixed_salary"`
	ShowSalary         bool    `json:"show_salary"`
	SalaryCounted      bool    `json:"salary_counted"`
	PaidDays           float64 `json:"paid_days"`
	NormDays           float64 `json:"norm_days"`
	BaseSalary         float64 `json:"base_salary"`
	BaseSalaryCents    int64   `json:"base_salary_cents"`
	AutoAccrue         bool    `json:"auto_accrue"`
	HasMonthlyOverride bool    `json:"has_monthly_override"`
	EffectiveAmount    float64 `json:"effective_amount"`
	EffectiveCents     int64   `json:"effective_cents"`
	Source             string  `json:"source"` // manual | auto | none
	OverrideNote       string  `json:"override_note"`
	IsMonthClosed      bool    `json:"is_month_closed"`
}

type MonthlyAccrual struct {
	ID          int64   `json:"id"`
	ProfileID   int64   `json:"profile_id"`
	ProfileName string  `json:"profile_name"`
	YearMonth   string  `json:"year_month"`
	AccrualType string  `json:"accrual_type"`
	Title       string  `json:"title"`
	Amount      float64 `json:"amount"`
	AmountCents int64   `json:"amount_cents"`
	Currency    string  `json:"currency"`
	AccrualDate string  `json:"accrual_date"`
	Comment     string  `json:"comment"`
	IsPaid      bool    `json:"is_paid"`
	PaidAt      *string `json:"paid_at,omitempty"`
	CreatedAt   string  `json:"created_at"`
	UpdatedAt   string  `json:"updated_at"`
}

type ClosedMonthInfo struct {
	ProfileID   int64  `json:"profile_id"`
	ProfileName string `json:"profile_name"`
	YearMonth   string `json:"year_month"`
	ClosedAt    string `json:"closed_at"`
	Note        string `json:"note"`
}

type MonthOverview struct {
	YearMonth         string               `json:"year_month"`
	Salaries          []ProfileSalaryState `json:"salaries"`
	SalaryTotal       float64              `json:"salary_total"`
	SalaryTotalCents  int64                `json:"salary_total_cents"`
	Accruals          []MonthlyAccrual     `json:"accruals"`
	AccrualsTotal     float64              `json:"accruals_total"`
	AccrualsTotalCent int64                `json:"accruals_total_cents"`
	ClosedMonths      []ClosedMonthInfo    `json:"closed_months"`
	Payouts           []SalaryPayout       `json:"payouts"`
}

type SalarySettingInput struct {
	ProfileID  int64   `json:"profile_id"`
	BaseSalary float64 `json:"base_salary"`
	AutoAccrue bool    `json:"auto_accrue"`
}

type SalaryOverrideInput struct {
	ProfileID int64   `json:"profile_id"`
	YearMonth string  `json:"year_month"`
	Amount    float64 `json:"amount"`
	Note      string  `json:"note"`
}

type AccrualInput struct {
	ProfileID   int64   `json:"profile_id"`
	YearMonth   string  `json:"year_month"`
	AccrualType string  `json:"accrual_type"`
	Title       string  `json:"title"`
	Amount      float64 `json:"amount"`
	Currency    string  `json:"currency,omitempty"`
	AccrualDate string  `json:"accrual_date"`
	Comment     string  `json:"comment"`
}

type Service struct {
	db       *sql.DB
	profiles *profiles.Service

	httpClient      *http.Client
	calMu           sync.Mutex
	calFailAt       map[string]time.Time
	calGlobalFailAt time.Time
	calInFlight     map[string]bool
	calWG           sync.WaitGroup
}

func NewService(db *sql.DB, profilesSvc *profiles.Service) *Service {
	return &Service{
		db:          db,
		profiles:    profilesSvc,
		calFailAt:   map[string]time.Time{},
		calInFlight: map[string]bool{},
	}
}

func (s *Service) IsMonthClosed(ctx context.Context, userID, profileID int64, yearMonth string) (bool, error) {
	var cnt int
	err := s.db.QueryRowContext(ctx, `
		SELECT COUNT(1)
		FROM closed_months
		WHERE user_id = ? AND profile_id = ? AND year_month = ?
	`, userID, profileID, yearMonth).Scan(&cnt)
	if err != nil {
		return false, fmt.Errorf("check closed month: %w", err)
	}
	return cnt > 0, nil
}

func (s *Service) EnsureMonthOpen(ctx context.Context, userID, profileID int64, yearMonth string) error {
	closed, err := s.IsMonthClosed(ctx, userID, profileID, yearMonth)
	if err != nil {
		return err
	}
	if closed {
		return model.NewConflictError(fmt.Sprintf("месяц %s для этого профиля закрыт для изменений", yearMonth))
	}
	return nil
}

func (s *Service) CloseMonth(ctx context.Context, userID, profileID int64, yearMonth, note string) error {
	if err := s.profiles.VerifyOwnership(ctx, userID, profileID); err != nil {
		return err
	}
	_, _, ym, err := model.MonthBounds(yearMonth)
	if err != nil {
		return err
	}
	_, err = s.db.ExecContext(ctx, `
		INSERT INTO closed_months (user_id, profile_id, year_month, note)
		VALUES (?, ?, ?, ?)
		ON CONFLICT(user_id, profile_id, year_month) DO UPDATE SET
			note = excluded.note,
			closed_at = strftime('%Y-%m-%dT%H:%M:%SZ', 'now')
	`, userID, profileID, ym, strings.TrimSpace(note))
	return err
}

func (s *Service) ReopenMonth(ctx context.Context, userID, profileID int64, yearMonth string) error {
	if err := s.profiles.VerifyOwnership(ctx, userID, profileID); err != nil {
		return err
	}
	_, _, ym, err := model.MonthBounds(yearMonth)
	if err != nil {
		return err
	}
	_, err = s.db.ExecContext(ctx, `
		DELETE FROM closed_months WHERE user_id = ? AND profile_id = ? AND year_month = ?
	`, userID, profileID, ym)
	return err
}

func (s *Service) ListClosedMonths(ctx context.Context, userID int64, yearMonth string, profileID *int64) ([]ClosedMonthInfo, error) {
	var where []string
	var args []any
	where = append(where, "cm.user_id = ?")
	args = append(args, userID)
	if yearMonth != "" {
		where = append(where, "cm.year_month = ?")
		args = append(args, yearMonth)
	}
	if profileID != nil && *profileID > 0 {
		where = append(where, "cm.profile_id = ?")
		args = append(args, *profileID)
	}
	rows, err := s.db.QueryContext(ctx, fmt.Sprintf(`
		SELECT cm.profile_id, wp.name, cm.year_month, cm.closed_at, cm.note
		FROM closed_months cm
		JOIN work_profiles wp ON wp.id = cm.profile_id
		WHERE %s
		ORDER BY cm.year_month DESC, wp.sort_order ASC
	`, strings.Join(where, " AND ")), args...)
	if err != nil {
		return nil, fmt.Errorf("list closed months: %w", err)
	}
	defer rows.Close()

	list := []ClosedMonthInfo{}
	for rows.Next() {
		var c ClosedMonthInfo
		if err := rows.Scan(&c.ProfileID, &c.ProfileName, &c.YearMonth, &c.ClosedAt, &c.Note); err != nil {
			return nil, err
		}
		list = append(list, c)
	}
	return list, rows.Err()
}

func (s *Service) GetOverview(ctx context.Context, userID int64, yearMonth string, profileID *int64) (*MonthOverview, error) {
	_, _, ym, err := model.MonthBounds(yearMonth)
	if err != nil {
		return nil, err
	}
	if profileID != nil && *profileID > 0 {
		if err := s.profiles.VerifyOwnership(ctx, userID, *profileID); err != nil {
			return nil, err
		}
	}

	salaries, salaryTotalCents, err := s.ListProfileSalaries(ctx, userID, ym, profileID)
	if err != nil {
		return nil, err
	}

	closedMonths, err := s.ListClosedMonths(ctx, userID, ym, profileID)
	if err != nil {
		return nil, err
	}
	closedSet := map[int64]bool{}
	for _, cm := range closedMonths {
		closedSet[cm.ProfileID] = true
	}
	for i := range salaries {
		salaries[i].IsMonthClosed = closedSet[salaries[i].ProfileID]
	}

	var where []string
	var args []any
	where = append(where, "wp.user_id = ?", "ma.year_month = ?")
	args = append(args, userID, ym)
	if profileID != nil && *profileID > 0 {
		where = append(where, "ma.profile_id = ?")
		args = append(args, *profileID)
	}

	rows, err := s.db.QueryContext(ctx, fmt.Sprintf(`
		SELECT ma.id, ma.profile_id, wp.name, ma.year_month, ma.accrual_type,
		       ma.title, ma.amount_cents,
		       CASE WHEN ma.currency <> '' THEN ma.currency ELSE COALESCE(json_extract(ps.payment_rules_json, '$.currency'), 'BYN') END,
		       ma.accrual_date, ma.comment, ma.is_paid, ma.paid_at,
		       ma.created_at, ma.updated_at
		FROM monthly_accruals ma
		JOIN work_profiles wp ON wp.id = ma.profile_id
		LEFT JOIN profile_settings ps ON ps.profile_id = wp.id
		WHERE %s
		ORDER BY ma.accrual_date DESC, ma.id DESC
	`, strings.Join(where, " AND ")), args...)
	if err != nil {
		return nil, fmt.Errorf("list accruals: %w", err)
	}
	defer rows.Close()

	accruals := []MonthlyAccrual{}
	var accrualsTotalCents int64
	for rows.Next() {
		a, err := scanAccrual(rows)
		if err != nil {
			return nil, err
		}
		accruals = append(accruals, a)
		accrualsTotalCents += a.AmountCents
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate accruals: %w", err)
	}

	payouts, err := s.ListPayouts(ctx, userID, ym, profileID)
	if err != nil {
		return nil, err
	}

	return &MonthOverview{
		YearMonth:         ym,
		Salaries:          salaries,
		SalaryTotal:       model.CentsToFloat(salaryTotalCents),
		SalaryTotalCents:  salaryTotalCents,
		Accruals:          accruals,
		AccrualsTotal:     model.CentsToFloat(accrualsTotalCents),
		AccrualsTotalCent: accrualsTotalCents,
		ClosedMonths:      closedMonths,
		Payouts:           payouts,
	}, nil
}

func (s *Service) ListProfileSalaries(ctx context.Context, userID int64, ym string, profileID *int64) ([]ProfileSalaryState, int64, error) {
	var where []string
	var args []any
	args = append(args, ym, userID)
	where = append(where, "wp.user_id = ?", "wp.is_archived = 0")
	if profileID != nil && *profileID > 0 {
		where = append(where, "wp.id = ?")
		args = append(args, *profileID)
	}

	rows, err := s.db.QueryContext(ctx, fmt.Sprintf(`
		SELECT wp.id, wp.name,
		       COALESCE(NULLIF(json_extract(ps.payment_rules_json, '$.currency'), ''), 'BYN'),
		       COALESCE(json_extract(ps.payment_rules_json, '$.has_fixed_salary'), 0),
		       COALESCE(json_extract(ps.payment_rules_json, '$.show_salary'), 1),
		       COALESCE(json_extract(ps.payment_rules_json, '$.salary_counted'), 1),
		       COALESCE(json_extract(ps.payment_rules_json, '$.use_attendance_calendar'), 0),
		       COALESCE(json_extract(ps.payment_rules_json, '$.use_production_calendar'), 0),
		       COALESCE(NULLIF(json_extract(ps.payment_rules_json, '$.workdays_mask'), ''), '1111100'),
		       COALESCE(json_extract(ps.payment_rules_json, '$.salary_start_date'), ''),
		       COALESCE(json_extract(ps.payment_rules_json, '$.sick_pay_percent'), 80),
		       COALESCE(json_extract(ps.payment_rules_json, '$.study_pay_percent'), 100),
		       COALESCE(json_extract(ps.payment_rules_json, '$.extra_pay_percent'), 100),
		       COALESCE(ss.base_salary_cents, 0),
		       COALESCE(ss.auto_accrue, 0),
		       smo.amount_cents,
		       COALESCE(smo.note, '')
		FROM work_profiles wp
		LEFT JOIN profile_settings ps ON ps.profile_id = wp.id
		LEFT JOIN salary_settings ss ON ss.profile_id = wp.id
		LEFT JOIN salary_monthly_overrides smo ON smo.profile_id = wp.id AND smo.year_month = ?
		WHERE %s
		ORDER BY wp.sort_order ASC, wp.id ASC
	`, strings.Join(where, " AND ")), args...)
	if err != nil {
		return nil, 0, fmt.Errorf("list profile salaries: %w", err)
	}
	defer rows.Close()

	// Phase 1: collect rows and close the cursor BEFORE per-profile calendar
	// computation (the SQLite pool is a single connection - computing inside
	// the open rows loop would deadlock).
	type rawSalary struct {
		st                          ProfileSalaryState
		useAtt, useProd             bool
		mask, startDate             string
		sickPct, studyPct, extraPct float64
		overrideCents               sql.NullInt64
	}
	var raws []rawSalary
	for rows.Next() {
		var r rawSalary
		var autoInt, hasFixedInt, showInt, countedInt, useAttInt, useProdInt int
		if err := rows.Scan(&r.st.ProfileID, &r.st.ProfileName, &r.st.Currency, &hasFixedInt, &showInt, &countedInt, &useAttInt, &useProdInt, &r.mask, &r.startDate, &r.sickPct, &r.studyPct, &r.extraPct, &r.st.BaseSalaryCents, &autoInt, &r.overrideCents, &r.st.OverrideNote); err != nil {
			return nil, 0, err
		}
		r.st.HasFixedSalary = hasFixedInt != 0
		r.st.ShowSalary = showInt != 0
		r.st.SalaryCounted = countedInt != 0
		r.st.AutoAccrue = autoInt != 0
		r.useAtt = useAttInt != 0
		r.useProd = useProdInt != 0
		raws = append(raws, r)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, fmt.Errorf("iterate profile salaries: %w", err)
	}
	_ = rows.Close()

	// Phase 2: compute effective salary per profile.
	list := []ProfileSalaryState{}
	var totalCents int64
	for _, r := range raws {
		st := r.st
		st.BaseSalary = model.CentsToFloat(st.BaseSalaryCents)
		if r.overrideCents.Valid {
			st.HasMonthlyOverride = true
			st.EffectiveCents = r.overrideCents.Int64
			st.Source = "manual"
		} else if st.AutoAccrue && st.BaseSalaryCents > 0 {
			if r.useAtt {
				cfg := attendanceConfig{
					WorkdaysMask: r.mask, StartDate: r.startDate,
					SickPayPercent: r.sickPct, StudyPayPercent: r.studyPct, ExtraPayPercent: r.extraPct,
					UseProductionCalendar: r.useProd, UseAttendanceCalendar: true,
				}
				if cfg.WorkdaysMask == "" {
					cfg.WorkdaysMask = "1111100"
				}
				mc, cerr := s.computeMonth(ctx, cfg, st.ProfileID, ym, st.BaseSalaryCents, false)
				if cerr == nil {
					st.EffectiveCents = mc.EffectiveCents
					st.PaidDays = mc.PaidDays
					st.NormDays = mc.NormDays
				} else {
					st.EffectiveCents = st.BaseSalaryCents
				}
			} else {
				st.EffectiveCents = st.BaseSalaryCents
			}
			st.Source = "auto"
		} else {
			st.EffectiveCents = 0
			st.Source = "none"
		}
		st.EffectiveAmount = model.CentsToFloat(st.EffectiveCents)
		if st.SalaryCounted {
			totalCents += st.EffectiveCents
		}
		list = append(list, st)
	}
	return list, totalCents, nil
}

func (s *Service) UpsertSalarySetting(ctx context.Context, userID int64, input SalarySettingInput) error {
	if err := s.profiles.VerifyOwnership(ctx, userID, input.ProfileID); err != nil {
		return err
	}
	if input.BaseSalary < 0 {
		return model.NewValidationError("оклад не может быть отрицательным")
	}
	autoInt := 0
	if input.AutoAccrue {
		autoInt = 1
	}
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO salary_settings (profile_id, base_salary_cents, auto_accrue, updated_at)
		VALUES (?, ?, ?, strftime('%Y-%m-%dT%H:%M:%SZ', 'now'))
		ON CONFLICT(profile_id) DO UPDATE SET
			base_salary_cents = excluded.base_salary_cents,
			auto_accrue = excluded.auto_accrue,
			updated_at = excluded.updated_at
	`, input.ProfileID, model.RoundCents(input.BaseSalary), autoInt)
	return err
}

func (s *Service) UpsertMonthlyOverride(ctx context.Context, userID int64, input SalaryOverrideInput) error {
	if err := s.profiles.VerifyOwnership(ctx, userID, input.ProfileID); err != nil {
		return err
	}
	_, _, ym, err := model.MonthBounds(input.YearMonth)
	if err != nil {
		return err
	}
	if err := s.EnsureMonthOpen(ctx, userID, input.ProfileID, ym); err != nil {
		return err
	}
	if input.Amount < 0 {
		return model.NewValidationError("сумма оклада не может быть отрицательной")
	}
	_, err = s.db.ExecContext(ctx, `
		INSERT INTO salary_monthly_overrides (profile_id, year_month, amount_cents, note, updated_at)
		VALUES (?, ?, ?, ?, strftime('%Y-%m-%dT%H:%M:%SZ', 'now'))
		ON CONFLICT(profile_id, year_month) DO UPDATE SET
			amount_cents = excluded.amount_cents,
			note = excluded.note,
			updated_at = excluded.updated_at
	`, input.ProfileID, ym, model.RoundCents(input.Amount), strings.TrimSpace(input.Note))
	return err
}

func (s *Service) ClearMonthlyOverride(ctx context.Context, userID, profileID int64, yearMonth string) error {
	if err := s.profiles.VerifyOwnership(ctx, userID, profileID); err != nil {
		return err
	}
	_, _, ym, err := model.MonthBounds(yearMonth)
	if err != nil {
		return err
	}
	if err := s.EnsureMonthOpen(ctx, userID, profileID, ym); err != nil {
		return err
	}
	_, err = s.db.ExecContext(ctx, `DELETE FROM salary_monthly_overrides WHERE profile_id = ? AND year_month = ?`, profileID, ym)
	return err
}

func (s *Service) CreateAccrual(ctx context.Context, userID int64, input AccrualInput) (*MonthlyAccrual, error) {
	if err := s.profiles.VerifyOwnership(ctx, userID, input.ProfileID); err != nil {
		return nil, err
	}
	if !IsValidType(input.AccrualType) {
		return nil, model.NewValidationError("недопустимый тип начисления")
	}
	title := strings.TrimSpace(input.Title)
	if title == "" {
		return nil, model.NewValidationError("описание начисления обязательно")
	}
	if input.AccrualType != TypeAdjustment && input.Amount < 0 {
		return nil, model.NewValidationError("сумма начисления не может быть отрицательной")
	}
	_, _, ym, err := model.MonthBounds(input.YearMonth)
	if err != nil {
		return nil, err
	}
	accrualDate := ym + "-01"
	if strings.TrimSpace(input.AccrualDate) != "" {
		accrualDate, err = model.ValidateDate(input.AccrualDate)
		if err != nil {
			return nil, err
		}
		if !strings.HasPrefix(accrualDate, ym) {
			ym = accrualDate[:7]
		}
	}
	if err := s.EnsureMonthOpen(ctx, userID, input.ProfileID, ym); err != nil {
		return nil, err
	}

	cur := strings.ToUpper(strings.TrimSpace(input.Currency))
	res, err := s.db.ExecContext(ctx, `
		INSERT INTO monthly_accruals (profile_id, year_month, accrual_type, title, amount_cents, currency, accrual_date, comment)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)
	`, input.ProfileID, ym, input.AccrualType, title, model.RoundCents(input.Amount), cur, accrualDate, strings.TrimSpace(input.Comment))
	if err != nil {
		return nil, fmt.Errorf("insert accrual: %w", err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		return nil, err
	}
	return s.GetAccrual(ctx, userID, id)
}

func (s *Service) GetAccrual(ctx context.Context, userID, id int64) (*MonthlyAccrual, error) {
	row := s.db.QueryRowContext(ctx, `
		SELECT ma.id, ma.profile_id, wp.name, ma.year_month, ma.accrual_type,
		       ma.title, ma.amount_cents,
		       CASE WHEN ma.currency <> '' THEN ma.currency ELSE COALESCE(json_extract(ps.payment_rules_json, '$.currency'), 'BYN') END,
		       ma.accrual_date, ma.comment, ma.is_paid, ma.paid_at,
		       ma.created_at, ma.updated_at
		FROM monthly_accruals ma
		JOIN work_profiles wp ON wp.id = ma.profile_id
		LEFT JOIN profile_settings ps ON ps.profile_id = wp.id
		WHERE ma.id = ? AND wp.user_id = ?
	`, id, userID)
	a, err := scanAccrual(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, model.ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("get accrual: %w", err)
	}
	return &a, nil
}

func (s *Service) SetAccrualPaid(ctx context.Context, userID, id int64, paid bool) (*MonthlyAccrual, error) {
	item, err := s.GetAccrual(ctx, userID, id)
	if err != nil {
		return nil, err
	}
	if err := s.EnsureMonthOpen(ctx, userID, item.ProfileID, item.YearMonth); err != nil {
		return nil, err
	}
	if paid {
		_, err := s.db.ExecContext(ctx, `
			UPDATE monthly_accruals
			SET is_paid = 1, paid_at = COALESCE(paid_at, strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
			    updated_at = strftime('%Y-%m-%dT%H:%M:%SZ', 'now')
			WHERE id = ?
		`, id)
		if err != nil {
			return nil, err
		}
	} else {
		_, err := s.db.ExecContext(ctx, `
			UPDATE monthly_accruals
			SET is_paid = 0, paid_at = NULL, updated_at = strftime('%Y-%m-%dT%H:%M:%SZ', 'now')
			WHERE id = ?
		`, id)
		if err != nil {
			return nil, err
		}
	}
	return s.GetAccrual(ctx, userID, id)
}

func (s *Service) DeleteAccrual(ctx context.Context, userID, id int64) error {
	item, err := s.GetAccrual(ctx, userID, id)
	if err != nil {
		return err
	}
	if err := s.EnsureMonthOpen(ctx, userID, item.ProfileID, item.YearMonth); err != nil {
		return err
	}
	_, err = s.db.ExecContext(ctx, `DELETE FROM monthly_accruals WHERE id = ?`, id)
	return err
}

type rowScanner interface {
	Scan(dest ...any) error
}

func scanAccrual(r rowScanner) (MonthlyAccrual, error) {
	var a MonthlyAccrual
	var paidInt int
	var paidAt sql.NullString
	if err := r.Scan(
		&a.ID, &a.ProfileID, &a.ProfileName, &a.YearMonth, &a.AccrualType,
		&a.Title, &a.AmountCents, &a.Currency, &a.AccrualDate, &a.Comment, &paidInt, &paidAt,
		&a.CreatedAt, &a.UpdatedAt,
	); err != nil {
		return MonthlyAccrual{}, err
	}
	a.IsPaid = paidInt != 0
	if paidAt.Valid && paidAt.String != "" {
		a.PaidAt = &paidAt.String
	}
	a.Amount = model.CentsToFloat(a.AmountCents)
	return a, nil
}
