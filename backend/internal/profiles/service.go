package profiles

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/avpdev/obol/internal/model"
)

type EnabledSections struct {
	Dashboard   bool `json:"dashboard"`
	Orders      bool `json:"orders"`
	Timesheet   bool `json:"timesheet"`
	WorkHistory bool `json:"work_history"`
	Accruals    bool `json:"accruals"`
	Catalog     bool `json:"catalog"`
}

type AccountingModel struct {
	TrackWorks              bool `json:"track_works"`
	TrackTripsObjects       bool `json:"track_trips_objects"`
	TrackQuantityUnits      bool `json:"track_quantity_units"`
	TrackTariffs            bool `json:"track_tariffs"`
	TrackAdditionalAccruals bool `json:"track_additional_accruals"`
	TrackOrders             bool `json:"track_orders"`
	TrackClients            bool `json:"track_clients"`
	TrackDeadlines          bool `json:"track_deadlines"`
	TrackOrderPrice         bool `json:"track_order_price"`
	FixedPaymentMode        bool `json:"fixed_payment_mode"`
}

type PaymentRules struct {
	HasFixedSalary bool   `json:"has_fixed_salary"`
	Currency       string `json:"currency"`
	MultiCurrency  bool   `json:"multi_currency"`
	RateMode       string `json:"rate_mode"` // piecework | hourly | fixed | mixed
	// Salary display / counting switches (independent of has_fixed_salary).
	ShowSalary    bool `json:"show_salary"`
	SalaryCounted bool `json:"salary_counted"`
	// Attendance calendar (proportional salary).
	UseAttendanceCalendar bool    `json:"use_attendance_calendar"`
	UseProductionCalendar bool    `json:"use_production_calendar"`
	WorkdaysMask          string  `json:"workdays_mask"` // 7 chars Mon..Sun, '1' = working day
	SalaryStartDate       string  `json:"salary_start_date"`
	SickPayPercent        float64 `json:"sick_pay_percent"`
	StudyPayPercent       float64 `json:"study_pay_percent"`
	ExtraPayPercent       float64 `json:"extra_pay_percent"`
	// Telegram attendance poll.
	TelegramPollEnabled bool   `json:"telegram_poll_enabled"`
	TelegramPollMode    string `json:"telegram_poll_mode"`    // weekly | monthly
	TelegramPollWeekday int    `json:"telegram_poll_weekday"` // ISO 1=Mon..7=Sun
	TelegramPollTime    string `json:"telegram_poll_time"`    // HH:MM
	// Telegram daily work reminder (only on active workdays in WorkdaysMask).
	WorkRemindEnabled bool   `json:"work_remind_enabled"`
	WorkRemindTime    string `json:"work_remind_time"` // HH:MM
	// Payout schedule (advance + final salary).
	AdvanceDay       int     `json:"advance_day"`        // 1..31, 0 = disabled
	AdvanceAmount    float64 `json:"advance_amount"`     // fixed advance in profile currency
	AdvanceNextMonth bool    `json:"advance_next_month"` // true = advance for month M is paid in M+1
	SalaryPayDay     int     `json:"salary_pay_day"`     // 1..31 in next month, 0 = disabled
}

type CustomOrderField struct {
	Key      string   `json:"key"`
	Label    string   `json:"label"`
	Type     string   `json:"type"` // text | number | date | select
	Required bool     `json:"required"`
	Options  []string `json:"options,omitempty"`
}

type Settings struct {
	EnabledSections   EnabledSections    `json:"enabled_sections"`
	AccountingModel   AccountingModel    `json:"accounting_model"`
	PaymentRules      PaymentRules       `json:"payment_rules"`
	CustomOrderFields []CustomOrderField `json:"custom_order_fields"`
	OrderStatuses     []string           `json:"order_statuses"`
}

type Profile struct {
	ID           int64    `json:"id"`
	UserID       int64    `json:"user_id"`
	Name         string   `json:"name"`
	Description  string   `json:"description"`
	ActivityType string   `json:"activity_type"`
	SortOrder    int      `json:"sort_order"`
	IsArchived   bool     `json:"is_archived"`
	Settings     Settings `json:"settings"`
	CreatedAt    string   `json:"created_at"`
	UpdatedAt    string   `json:"updated_at"`
}

type UpsertInput struct {
	Name         string    `json:"name"`
	Description  string    `json:"description"`
	ActivityType string    `json:"activity_type"`
	SortOrder    int       `json:"sort_order"`
	IsArchived   bool      `json:"is_archived"`
	Settings     *Settings `json:"settings,omitempty"`
}

type Service struct {
	db *sql.DB
}

func NewService(db *sql.DB) *Service {
	return &Service{db: db}
}

func DefaultSettings() Settings {
	return Settings{
		EnabledSections: EnabledSections{
			Dashboard:   true,
			Orders:      true,
			Timesheet:   true,
			WorkHistory: true,
			Accruals:    true,
			Catalog:     true,
		},
		AccountingModel: AccountingModel{
			TrackWorks:              true,
			TrackTripsObjects:       true,
			TrackQuantityUnits:      true,
			TrackTariffs:            true,
			TrackAdditionalAccruals: true,
			TrackOrders:             true,
			TrackClients:            true,
			TrackDeadlines:          true,
			TrackOrderPrice:         true,
		},
		PaymentRules: PaymentRules{
			HasFixedSalary:      false,
			Currency:            "BYN",
			RateMode:            "mixed",
			ShowSalary:          true,
			SalaryCounted:       true,
			WorkdaysMask:        "1111100",
			SickPayPercent:      80,
			StudyPayPercent:     100,
			ExtraPayPercent:     100,
			TelegramPollMode:    "weekly",
			TelegramPollWeekday: 5,
			TelegramPollTime:    "19:00",
			WorkRemindEnabled:   false,
			WorkRemindTime:      "19:00",
		},
		CustomOrderFields: []CustomOrderField{},
		OrderStatuses:     []string{"new", "in_progress", "pending", "completed", "cancelled"},
	}
}

func (s *Service) List(ctx context.Context, userID int64, includeArchived bool) ([]Profile, error) {
	query := `
		SELECT p.id, p.user_id, p.name, p.description, p.activity_type, p.sort_order, p.is_archived,
		       p.created_at, p.updated_at,
		       COALESCE(ps.enabled_sections_json, '{}'),
		       COALESCE(ps.accounting_model_json, '{}'),
		       COALESCE(ps.payment_rules_json, '{}'),
		       COALESCE(ps.custom_order_fields_json, '[]'),
		       COALESCE(ps.order_statuses_json, '["new","in_progress","pending","completed","cancelled"]')
		FROM work_profiles p
		LEFT JOIN profile_settings ps ON ps.profile_id = p.id
		WHERE p.user_id = ?
	`
	if !includeArchived {
		query += ` AND p.is_archived = 0`
	}
	query += ` ORDER BY p.sort_order ASC, p.id ASC`

	rows, err := s.db.QueryContext(ctx, query, userID)
	if err != nil {
		return nil, fmt.Errorf("list profiles: %w", err)
	}
	defer rows.Close()

	result := []Profile{}
	for rows.Next() {
		p, err := scanProfile(rows)
		if err != nil {
			return nil, err
		}
		result = append(result, p)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate profiles: %w", err)
	}
	return result, nil
}

func (s *Service) Get(ctx context.Context, userID, profileID int64) (*Profile, error) {
	row := s.db.QueryRowContext(ctx, `
		SELECT p.id, p.user_id, p.name, p.description, p.activity_type, p.sort_order, p.is_archived,
		       p.created_at, p.updated_at,
		       COALESCE(ps.enabled_sections_json, '{}'),
		       COALESCE(ps.accounting_model_json, '{}'),
		       COALESCE(ps.payment_rules_json, '{}'),
		       COALESCE(ps.custom_order_fields_json, '[]'),
		       COALESCE(ps.order_statuses_json, '["new","in_progress","pending","completed","cancelled"]')
		FROM work_profiles p
		LEFT JOIN profile_settings ps ON ps.profile_id = p.id
		WHERE p.id = ? AND p.user_id = ?
	`, profileID, userID)

	p, err := scanProfile(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, model.ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("get profile: %w", err)
	}
	return &p, nil
}

func (s *Service) VerifyOwnership(ctx context.Context, userID, profileID int64) error {
	var exists int
	err := s.db.QueryRowContext(ctx, `SELECT 1 FROM work_profiles WHERE id = ? AND user_id = ?`, profileID, userID).Scan(&exists)
	if errors.Is(err, sql.ErrNoRows) {
		return model.ErrNotFound
	}
	if err != nil {
		return fmt.Errorf("verify profile ownership: %w", err)
	}
	return nil
}

func (s *Service) Create(ctx context.Context, userID int64, input UpsertInput) (*Profile, error) {
	name := strings.TrimSpace(input.Name)
	if name == "" {
		return nil, model.NewValidationError("название профиля обязательно")
	}

	cfg := DefaultSettings()
	if input.Settings != nil {
		cfg = normalizeSettings(*input.Settings)
	}

	secJSON, modelJSON, payJSON, fieldsJSON, statusesJSON, err := marshalSettings(cfg)
	if err != nil {
		return nil, err
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("begin create profile tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	res, err := tx.ExecContext(ctx, `
		INSERT INTO work_profiles (user_id, name, description, activity_type, sort_order, is_archived)
		VALUES (?, ?, ?, ?, ?, ?)
	`, userID, name, strings.TrimSpace(input.Description), strings.TrimSpace(input.ActivityType), input.SortOrder, boolToInt(input.IsArchived))
	if err != nil {
		return nil, fmt.Errorf("insert profile: %w", err)
	}
	profileID, err := res.LastInsertId()
	if err != nil {
		return nil, fmt.Errorf("profile last insert id: %w", err)
	}

	if _, err := tx.ExecContext(ctx, `
		INSERT INTO profile_settings (profile_id, enabled_sections_json, accounting_model_json, payment_rules_json, custom_order_fields_json, order_statuses_json)
		VALUES (?, ?, ?, ?, ?, ?)
	`, profileID, secJSON, modelJSON, payJSON, fieldsJSON, statusesJSON); err != nil {
		return nil, fmt.Errorf("insert profile settings: %w", err)
	}

	if _, err := tx.ExecContext(ctx, `
		INSERT INTO salary_settings (profile_id, base_salary_cents, auto_accrue)
		VALUES (?, 0, 0)
	`, profileID); err != nil {
		return nil, fmt.Errorf("insert salary defaults: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("commit create profile: %w", err)
	}

	return s.Get(ctx, userID, profileID)
}

func (s *Service) Update(ctx context.Context, userID, profileID int64, input UpsertInput) (*Profile, error) {
	existing, err := s.Get(ctx, userID, profileID)
	if err != nil {
		return nil, err
	}

	name := strings.TrimSpace(input.Name)
	if name == "" {
		return nil, model.NewValidationError("название профиля обязательно")
	}

	cfg := existing.Settings
	if input.Settings != nil {
		cfg = normalizeSettings(*input.Settings)
	}
	secJSON, modelJSON, payJSON, fieldsJSON, statusesJSON, err := marshalSettings(cfg)
	if err != nil {
		return nil, err
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("begin update profile tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	if _, err := tx.ExecContext(ctx, `
		UPDATE work_profiles
		SET name = ?, description = ?, activity_type = ?, sort_order = ?, is_archived = ?,
		    updated_at = strftime('%Y-%m-%dT%H:%M:%SZ', 'now')
		WHERE id = ? AND user_id = ?
	`, name, strings.TrimSpace(input.Description), strings.TrimSpace(input.ActivityType), input.SortOrder, boolToInt(input.IsArchived), profileID, userID); err != nil {
		return nil, fmt.Errorf("update profile: %w", err)
	}

	if _, err := tx.ExecContext(ctx, `
		INSERT INTO profile_settings (profile_id, enabled_sections_json, accounting_model_json, payment_rules_json, custom_order_fields_json, order_statuses_json, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, strftime('%Y-%m-%dT%H:%M:%SZ', 'now'))
		ON CONFLICT(profile_id) DO UPDATE SET
			enabled_sections_json = excluded.enabled_sections_json,
			accounting_model_json = excluded.accounting_model_json,
			payment_rules_json = excluded.payment_rules_json,
			custom_order_fields_json = excluded.custom_order_fields_json,
			order_statuses_json = excluded.order_statuses_json,
			updated_at = excluded.updated_at
	`, profileID, secJSON, modelJSON, payJSON, fieldsJSON, statusesJSON); err != nil {
		return nil, fmt.Errorf("upsert profile settings: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("commit update profile: %w", err)
	}

	return s.Get(ctx, userID, profileID)
}

func (s *Service) Delete(ctx context.Context, userID, profileID int64) error {
	if err := s.VerifyOwnership(ctx, userID, profileID); err != nil {
		return err
	}
	if _, err := s.db.ExecContext(ctx, `DELETE FROM work_profiles WHERE id = ? AND user_id = ?`, profileID, userID); err != nil {
		return fmt.Errorf("delete profile: %w", err)
	}
	return nil
}

type rowScanner interface {
	Scan(dest ...any) error
}

func scanProfile(r rowScanner) (Profile, error) {
	var p Profile
	var archivedInt int
	var secJSON, modelJSON, payJSON, fieldsJSON, statusesJSON string
	if err := r.Scan(
		&p.ID, &p.UserID, &p.Name, &p.Description, &p.ActivityType, &p.SortOrder, &archivedInt,
		&p.CreatedAt, &p.UpdatedAt,
		&secJSON, &modelJSON, &payJSON, &fieldsJSON, &statusesJSON,
	); err != nil {
		return Profile{}, err
	}
	p.IsArchived = archivedInt != 0
	p.Settings = DefaultSettings()
	_ = json.Unmarshal([]byte(secJSON), &p.Settings.EnabledSections)
	_ = json.Unmarshal([]byte(modelJSON), &p.Settings.AccountingModel)
	_ = json.Unmarshal([]byte(payJSON), &p.Settings.PaymentRules)
	_ = json.Unmarshal([]byte(fieldsJSON), &p.Settings.CustomOrderFields)
	_ = json.Unmarshal([]byte(statusesJSON), &p.Settings.OrderStatuses)
	p.Settings = normalizeSettings(p.Settings)
	return p, nil
}

func normalizeSettings(cfg Settings) Settings {
	if cfg.PaymentRules.Currency == "" {
		cfg.PaymentRules.Currency = "BYN"
	}
	if cfg.PaymentRules.RateMode == "" {
		cfg.PaymentRules.RateMode = "mixed"
	}
	pr := &cfg.PaymentRules
	if len(pr.WorkdaysMask) != 7 {
		pr.WorkdaysMask = "1111100"
	} else {
		mask := []byte(pr.WorkdaysMask)
		for i, b := range mask {
			if b != '0' && b != '1' {
				mask[i] = '0'
			}
		}
		pr.WorkdaysMask = string(mask)
	}
	if pr.SalaryStartDate != "" {
		if _, err := time.Parse("2006-01-02", pr.SalaryStartDate); err != nil {
			pr.SalaryStartDate = ""
		}
	}
	if pr.SickPayPercent < 0 {
		pr.SickPayPercent = 80
	}
	if pr.SickPayPercent > 100 {
		pr.SickPayPercent = 100
	}
	if pr.StudyPayPercent < 0 {
		pr.StudyPayPercent = 100
	}
	if pr.StudyPayPercent > 100 {
		pr.StudyPayPercent = 100
	}
	if pr.ExtraPayPercent < 0 {
		pr.ExtraPayPercent = 100
	}
	if pr.ExtraPayPercent > 300 {
		pr.ExtraPayPercent = 300
	}
	if pr.TelegramPollMode != "monthly" {
		pr.TelegramPollMode = "weekly"
	}
	if pr.TelegramPollWeekday < 1 || pr.TelegramPollWeekday > 7 {
		pr.TelegramPollWeekday = 5
	}
	if _, err := time.Parse("15:04", pr.TelegramPollTime); err != nil {
		pr.TelegramPollTime = "19:00"
	}
	if _, err := time.Parse("15:04", pr.WorkRemindTime); err != nil {
		pr.WorkRemindTime = "19:00"
	}
	if pr.AdvanceDay < 0 || pr.AdvanceDay > 31 {
		pr.AdvanceDay = 0
	}
	if pr.AdvanceAmount < 0 {
		pr.AdvanceAmount = 0
	}
	if pr.SalaryPayDay < 0 || pr.SalaryPayDay > 31 {
		pr.SalaryPayDay = 0
	}
	if cfg.CustomOrderFields == nil {
		cfg.CustomOrderFields = []CustomOrderField{}
	}
	if len(cfg.OrderStatuses) == 0 {
		cfg.OrderStatuses = []string{"new", "in_progress", "pending", "completed", "cancelled"}
	}
	return cfg
}

func marshalSettings(cfg Settings) (string, string, string, string, string, error) {
	sec, err := json.Marshal(cfg.EnabledSections)
	if err != nil {
		return "", "", "", "", "", err
	}
	mdl, err := json.Marshal(cfg.AccountingModel)
	if err != nil {
		return "", "", "", "", "", err
	}
	pay, err := json.Marshal(cfg.PaymentRules)
	if err != nil {
		return "", "", "", "", "", err
	}
	flds, err := json.Marshal(cfg.CustomOrderFields)
	if err != nil {
		return "", "", "", "", "", err
	}
	st, err := json.Marshal(cfg.OrderStatuses)
	if err != nil {
		return "", "", "", "", "", err
	}
	return string(sec), string(mdl), string(pay), string(flds), string(st), nil
}

func boolToInt(v bool) int {
	if v {
		return 1
	}
	return 0
}
