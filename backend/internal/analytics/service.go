package analytics

import (
	"context"
	"database/sql"
	"fmt"
	"math"
	"sort"
	"strings"
	"time"

	"github.com/avpdev/obol/internal/accruals"
	"github.com/avpdev/obol/internal/model"
	"github.com/avpdev/obol/internal/profiles"
)

var ruShortMonths = []string{"", "Янв", "Фев", "Мар", "Апр", "Май", "Июн", "Июл", "Авг", "Сен", "Окт", "Ноя", "Дек"}

type Totals struct {
	Works          float64 `json:"works"`
	WorksCents     int64   `json:"works_cents"`
	PaidWorks      float64 `json:"paid_works"`
	UnpaidWorks    float64 `json:"unpaid_works"`
	Salary         float64 `json:"salary"`
	SalaryCents    int64   `json:"salary_cents"`
	Accruals       float64 `json:"accruals"`
	AccrualsCents  int64   `json:"accruals_cents"`
	PaidAccruals   float64 `json:"paid_accruals"`
	UnpaidAccruals float64 `json:"unpaid_accruals"`
	Total          float64 `json:"total"`
	TotalCents     int64   `json:"total_cents"`
	PaidTotal      float64 `json:"paid_total"`
	UnpaidTotal    float64 `json:"unpaid_total"`
	EntriesCount   int     `json:"entries_count"`
	TotalQuantity  float64 `json:"total_quantity"`
}

type DayKPI struct {
	Date         string  `json:"date"`
	Amount       float64 `json:"amount"`
	AmountCents  int64   `json:"amount_cents"`
	EntriesCount int     `json:"entries_count"`
}

type OrdersSummary struct {
	ActiveCount    int `json:"active_count"`
	PendingCount   int `json:"pending_count"`
	OverdueCount   int `json:"overdue_count"`
	CompletedCount int `json:"completed_count"`
}

type Comparison struct {
	CompareMonth      string  `json:"compare_month"`
	CompareTotal      float64 `json:"compare_total"`
	CompareTotalCents int64   `json:"compare_total_cents"`
	Diff              float64 `json:"diff"`
	DiffCents         int64   `json:"diff_cents"`
	DiffPercent       float64 `json:"diff_percent"`
}

type MonthPoint struct {
	YearMonth     string  `json:"year_month"`
	Label         string  `json:"label"`
	Works         float64 `json:"works"`
	WorksCents    int64   `json:"works_cents"`
	Salary        float64 `json:"salary"`
	SalaryCents   int64   `json:"salary_cents"`
	Accruals      float64 `json:"accruals"`
	AccrualsCents int64   `json:"accruals_cents"`
	Total         float64 `json:"total"`
	TotalCents    int64   `json:"total_cents"`
}

type ProfileShare struct {
	ProfileID         int64   `json:"profile_id"`
	ProfileName       string  `json:"profile_name"`
	Currency          string  `json:"currency"`
	Works             float64 `json:"works"`
	Salary            float64 `json:"salary"`
	Accruals          float64 `json:"accruals"`
	Total             float64 `json:"total"`
	TotalCents        int64   `json:"total_cents"`
	EntriesCount      int     `json:"entries_count"`
	ActiveOrdersCount int     `json:"active_orders_count"`
	SharePercent      float64 `json:"share_percent"`
	IsMonthClosed     bool    `json:"is_month_closed"`
}

type CurrencySubtotal struct {
	Currency string  `json:"currency"`
	Works    float64 `json:"works"`
	Salary   float64 `json:"salary"`
	Accruals float64 `json:"accruals"`
	Total    float64 `json:"total"`
}

type WorkTypeShare struct {
	WorkTypeName  string  `json:"work_type_name"`
	Unit          string  `json:"unit"`
	AvgUnitPrice  float64 `json:"avg_unit_price"`
	TotalQuantity float64 `json:"total_quantity"`
	Total         float64 `json:"total"`
	TotalCents    int64   `json:"total_cents"`
	EntriesCount  int     `json:"entries_count"`
	SharePercent  float64 `json:"share_percent"`
}

type PeriodStats struct {
	FromMonth     string       `json:"from_month"`
	ToMonth       string       `json:"to_month"`
	MonthsCount   int          `json:"months_count"`
	Works         float64      `json:"works"`
	WorksCents    int64        `json:"works_cents"`
	Salary        float64      `json:"salary"`
	SalaryCents   int64        `json:"salary_cents"`
	Accruals      float64      `json:"accruals"`
	AccrualsCents int64        `json:"accruals_cents"`
	Total         float64      `json:"total"`
	TotalCents    int64        `json:"total_cents"`
	AvgMonthly    float64      `json:"avg_monthly"`
	Points        []MonthPoint `json:"points"`
}

type PayoutFlowItem struct {
	ProfileID   int64   `json:"profile_id"`
	ProfileName string  `json:"profile_name"`
	Currency    string  `json:"currency"`
	ForMonth    string  `json:"for_month"`
	Kind        string  `json:"kind"`   // advance | final
	Status      string  `json:"status"` // pending | confirmed
	Date        string  `json:"date"`   // paid_date (confirmed) or expected_date (pending)
	Amount      float64 `json:"amount"`
	AmountCents int64   `json:"amount_cents"`
}

type MonthCashflow struct {
	EarnedReceived   float64          `json:"earned_received"`
	EarnedRemaining  float64          `json:"earned_remaining"`
	NextPayoutDate   string           `json:"next_payout_date,omitempty"`
	NextPayoutAmount float64          `json:"next_payout_amount,omitempty"`
	ReceivedInMonth  float64          `json:"received_in_month"`
	ExpectedInMonth  float64          `json:"expected_in_month"`
	FromPrevReceived float64          `json:"from_prev_received"`
	FromPrevExpected float64          `json:"from_prev_expected"`
	Items            []PayoutFlowItem `json:"items"`
}

type DashboardResponse struct {
	YearMonth            string             `json:"year_month"`
	StartDate            string             `json:"start_date"`
	EndDate              string             `json:"end_date"`
	Currency             string             `json:"currency"`
	MixedCurrencies      bool               `json:"mixed_currencies"`
	CurrencyTotals       []CurrencySubtotal `json:"currency_totals"`
	Totals               Totals             `json:"totals"`
	Cashflow             MonthCashflow      `json:"cashflow"`
	SelectedDay          DayKPI             `json:"selected_day"`
	OrdersSummary        OrdersSummary      `json:"orders_summary"`
	Comparison           Comparison         `json:"comparison"`
	MonthlyDynamics      []MonthPoint       `json:"monthly_dynamics"`
	PeriodStats          PeriodStats        `json:"period_stats"`
	ProfileDistribution  []ProfileShare     `json:"profile_distribution"`
	WorkTypeDistribution []WorkTypeShare    `json:"work_type_distribution"`
}

type Service struct {
	db       *sql.DB
	profiles *profiles.Service
	accruals *accruals.Service
}

func NewService(db *sql.DB, profilesSvc *profiles.Service, accrualsSvc *accruals.Service) *Service {
	return &Service{db: db, profiles: profilesSvc, accruals: accrualsSvc}
}

func (s *Service) GetDashboard(ctx context.Context, userID int64, yearMonth, compareMonth, selectedDate, fromMonth, toMonth string, profileID *int64) (*DashboardResponse, error) {
	startDate, endDate, ym, err := model.MonthBounds(yearMonth)
	if err != nil {
		return nil, err
	}
	var activeCurrency string
	if profileID != nil && *profileID > 0 {
		p, err := s.profiles.Get(ctx, userID, *profileID)
		if err != nil {
			return nil, err
		}
		activeCurrency = p.Settings.PaymentRules.Currency
	}

	if compareMonth == "" {
		compareMonth, err = model.PrevMonth(ym)
		if err != nil {
			return nil, err
		}
	} else {
		_, _, compareMonth, err = model.MonthBounds(compareMonth)
		if err != nil {
			return nil, err
		}
	}

	if selectedDate == "" {
		selectedDate = time.Now().Format("2006-01-02")
	} else {
		selectedDate, err = model.ValidateDate(selectedDate)
		if err != nil {
			return nil, err
		}
	}

	totals, err := s.computeMonthTotals(ctx, userID, ym, profileID)
	if err != nil {
		return nil, err
	}
	compareTotals, err := s.computeMonthTotals(ctx, userID, compareMonth, profileID)
	if err != nil {
		return nil, err
	}

	diffCents := totals.TotalCents - compareTotals.TotalCents
	var diffPct float64
	if compareTotals.TotalCents > 0 {
		diffPct = math.Round((float64(diffCents)/float64(compareTotals.TotalCents))*1000.0) / 10.0
	} else if totals.TotalCents > 0 {
		diffPct = 100.0
	}

	dayKPI, err := s.computeDayKPI(ctx, userID, selectedDate, profileID)
	if err != nil {
		return nil, err
	}

	ordersSummary, err := s.computeOrdersSummary(ctx, userID, profileID)
	if err != nil {
		return nil, err
	}

	periodStats, err := s.computePeriodStats(ctx, userID, ym, fromMonth, toMonth, profileID)
	if err != nil {
		return nil, err
	}
	dynamics := periodStats.Points

	cashflow, err := s.computeCashflow(ctx, userID, ym, startDate, endDate, totals.TotalCents, profileID)
	if err != nil {
		return nil, err
	}

	profDist, err := s.computeProfileDistribution(ctx, userID, ym, startDate, endDate, totals.TotalCents)
	if err != nil {
		return nil, err
	}

	wtDist, err := s.computeWorkTypeDistribution(ctx, userID, startDate, endDate, profileID, totals.WorksCents)
	if err != nil {
		return nil, err
	}

	currencyTotalsMap := map[string]*CurrencySubtotal{}
	ensureCur := func(cur string) *CurrencySubtotal {
		if cur == "" {
			cur = "BYN"
		}
		sub, ok := currencyTotalsMap[cur]
		if !ok {
			sub = &CurrencySubtotal{Currency: cur}
			currencyTotalsMap[cur] = sub
		}
		return sub
	}
	for _, ps := range profDist {
		if profileID != nil && *profileID > 0 && ps.ProfileID != *profileID {
			continue
		}
		if ps.Salary != 0 {
			sub := ensureCur(ps.Currency)
			sub.Salary += ps.Salary
		}
	}

	// Sum works by effective item currency (supports multi-currency profiles).
	wWhere := []string{"wp.user_id = ?", "we.work_date >= ?", "we.work_date <= ?"}
	wArgs := []any{userID, startDate, endDate}
	if profileID != nil && *profileID > 0 {
		wWhere = append(wWhere, "we.profile_id = ?")
		wArgs = append(wArgs, *profileID)
	}
	if wRows, err := s.db.QueryContext(ctx, fmt.Sprintf(`
		SELECT CASE WHEN we.currency <> '' THEN we.currency ELSE COALESCE(json_extract(ps.payment_rules_json, '$.currency'), 'BYN') END AS cur,
		       COALESCE(SUM(we.total_cents), 0)
		FROM work_entries we
		JOIN work_profiles wp ON wp.id = we.profile_id
		LEFT JOIN profile_settings ps ON ps.profile_id = wp.id
		WHERE %s
		GROUP BY cur
	`, strings.Join(wWhere, " AND ")), wArgs...); err == nil {
		for wRows.Next() {
			var cur string
			var cents int64
			if err := wRows.Scan(&cur, &cents); err == nil && cents != 0 {
				ensureCur(cur).Works += model.CentsToFloat(cents)
			}
		}
		wRows.Close()
	}

	// Sum additional accruals by effective item currency.
	aWhere := []string{"wp.user_id = ?", "ma.year_month = ?"}
	aArgs := []any{userID, ym}
	if profileID != nil && *profileID > 0 {
		aWhere = append(aWhere, "ma.profile_id = ?")
		aArgs = append(aArgs, *profileID)
	}
	if aRows, err := s.db.QueryContext(ctx, fmt.Sprintf(`
		SELECT CASE WHEN ma.currency <> '' THEN ma.currency ELSE COALESCE(json_extract(ps.payment_rules_json, '$.currency'), 'BYN') END AS cur,
		       COALESCE(SUM(ma.amount_cents), 0)
		FROM monthly_accruals ma
		JOIN work_profiles wp ON wp.id = ma.profile_id
		LEFT JOIN profile_settings ps ON ps.profile_id = wp.id
		WHERE %s
		GROUP BY cur
	`, strings.Join(aWhere, " AND ")), aArgs...); err == nil {
		for aRows.Next() {
			var cur string
			var cents int64
			if err := aRows.Scan(&cur, &cents); err == nil && cents != 0 {
				ensureCur(cur).Accruals += model.CentsToFloat(cents)
			}
		}
		aRows.Close()
	}

	currencyTotals := make([]CurrencySubtotal, 0, len(currencyTotalsMap))
	for _, sub := range currencyTotalsMap {
		sub.Total = sub.Works + sub.Salary + sub.Accruals
		currencyTotals = append(currencyTotals, *sub)
	}
	sort.Slice(currencyTotals, func(i, j int) bool { return currencyTotals[i].Total > currencyTotals[j].Total })

	mixed := len(currencyTotals) > 1
	if activeCurrency == "" {
		if len(currencyTotals) == 1 {
			activeCurrency = currencyTotals[0].Currency
		} else {
			activeCurrency = "BYN"
		}
	}

	return &DashboardResponse{
		YearMonth:       ym,
		StartDate:       startDate,
		EndDate:         endDate,
		Currency:        activeCurrency,
		MixedCurrencies: mixed,
		CurrencyTotals:  currencyTotals,
		Totals:          totals,
		Cashflow:        cashflow,
		SelectedDay:     dayKPI,
		OrdersSummary:   ordersSummary,
		Comparison: Comparison{
			CompareMonth:      compareMonth,
			CompareTotal:      compareTotals.Total,
			CompareTotalCents: compareTotals.TotalCents,
			Diff:              model.CentsToFloat(diffCents),
			DiffCents:         diffCents,
			DiffPercent:       diffPct,
		},
		MonthlyDynamics:      dynamics,
		PeriodStats:          periodStats,
		ProfileDistribution:  profDist,
		WorkTypeDistribution: wtDist,
	}, nil
}

func (s *Service) computeMonthTotals(ctx context.Context, userID int64, ym string, profileID *int64) (Totals, error) {
	startDate, endDate, _, err := model.MonthBounds(ym)
	if err != nil {
		return Totals{}, err
	}

	var worksCents, paidWorksCents int64
	var entriesCount int
	var totalQty float64

	if profileID != nil && *profileID > 0 {
		err = s.db.QueryRowContext(ctx, `
			SELECT COALESCE(SUM(we.total_cents), 0),
			       COALESCE(SUM(CASE WHEN we.is_paid = 1 THEN we.total_cents ELSE 0 END), 0),
			       COUNT(1),
			       COALESCE(SUM(we.quantity), 0)
			FROM work_entries we
			JOIN work_profiles wp ON wp.id = we.profile_id
			WHERE wp.user_id = ? AND we.profile_id = ? AND we.work_date >= ? AND we.work_date <= ?
		`, userID, *profileID, startDate, endDate).Scan(&worksCents, &paidWorksCents, &entriesCount, &totalQty)
	} else {
		err = s.db.QueryRowContext(ctx, `
			SELECT COALESCE(SUM(we.total_cents), 0),
			       COALESCE(SUM(CASE WHEN we.is_paid = 1 THEN we.total_cents ELSE 0 END), 0),
			       COUNT(1),
			       COALESCE(SUM(we.quantity), 0)
			FROM work_entries we
			JOIN work_profiles wp ON wp.id = we.profile_id
			WHERE wp.user_id = ? AND we.work_date >= ? AND we.work_date <= ?
		`, userID, startDate, endDate).Scan(&worksCents, &paidWorksCents, &entriesCount, &totalQty)
	}
	if err != nil {
		return Totals{}, fmt.Errorf("sum work entries: %w", err)
	}

	_, salaryCents, err := s.accruals.ListProfileSalaries(ctx, userID, ym, profileID)
	if err != nil {
		return Totals{}, err
	}

	var accrualsCents, paidAccrualsCents int64
	if profileID != nil && *profileID > 0 {
		err = s.db.QueryRowContext(ctx, `
			SELECT COALESCE(SUM(ma.amount_cents), 0),
			       COALESCE(SUM(CASE WHEN ma.is_paid = 1 THEN ma.amount_cents ELSE 0 END), 0)
			FROM monthly_accruals ma
			JOIN work_profiles wp ON wp.id = ma.profile_id
			WHERE wp.user_id = ? AND ma.profile_id = ? AND ma.year_month = ?
		`, userID, *profileID, ym).Scan(&accrualsCents, &paidAccrualsCents)
	} else {
		err = s.db.QueryRowContext(ctx, `
			SELECT COALESCE(SUM(ma.amount_cents), 0),
			       COALESCE(SUM(CASE WHEN ma.is_paid = 1 THEN ma.amount_cents ELSE 0 END), 0)
			FROM monthly_accruals ma
			JOIN work_profiles wp ON wp.id = ma.profile_id
			WHERE wp.user_id = ? AND ma.year_month = ?
		`, userID, ym).Scan(&accrualsCents, &paidAccrualsCents)
	}
	if err != nil {
		return Totals{}, fmt.Errorf("sum accruals: %w", err)
	}

	// Financial invariant: Total = Works + Fixed Salary + Additional Accruals (never Order Price).
	totalCents := worksCents + salaryCents + accrualsCents
	unpaidWorksCents := worksCents - paidWorksCents
	unpaidAccrualsCents := accrualsCents - paidAccrualsCents
	paidTotalCents := paidWorksCents + paidAccrualsCents
	unpaidTotalCents := unpaidWorksCents + unpaidAccrualsCents

	return Totals{
		Works:          model.CentsToFloat(worksCents),
		WorksCents:     worksCents,
		PaidWorks:      model.CentsToFloat(paidWorksCents),
		UnpaidWorks:    model.CentsToFloat(unpaidWorksCents),
		Salary:         model.CentsToFloat(salaryCents),
		SalaryCents:    salaryCents,
		Accruals:       model.CentsToFloat(accrualsCents),
		AccrualsCents:  accrualsCents,
		PaidAccruals:   model.CentsToFloat(paidAccrualsCents),
		UnpaidAccruals: model.CentsToFloat(unpaidAccrualsCents),
		Total:          model.CentsToFloat(totalCents),
		TotalCents:     totalCents,
		PaidTotal:      model.CentsToFloat(paidTotalCents),
		UnpaidTotal:    model.CentsToFloat(unpaidTotalCents),
		EntriesCount:   entriesCount,
		TotalQuantity:  totalQty,
	}, nil
}

func (s *Service) computeDayKPI(ctx context.Context, userID int64, dateStr string, profileID *int64) (DayKPI, error) {
	var amountCents int64
	var cnt int
	var err error
	if profileID != nil && *profileID > 0 {
		err = s.db.QueryRowContext(ctx, `
			SELECT COALESCE(SUM(we.total_cents), 0), COUNT(1)
			FROM work_entries we
			JOIN work_profiles wp ON wp.id = we.profile_id
			WHERE wp.user_id = ? AND we.profile_id = ? AND we.work_date = ?
		`, userID, *profileID, dateStr).Scan(&amountCents, &cnt)
	} else {
		err = s.db.QueryRowContext(ctx, `
			SELECT COALESCE(SUM(we.total_cents), 0), COUNT(1)
			FROM work_entries we
			JOIN work_profiles wp ON wp.id = we.profile_id
			WHERE wp.user_id = ? AND we.work_date = ?
		`, userID, dateStr).Scan(&amountCents, &cnt)
	}
	if err != nil {
		return DayKPI{}, fmt.Errorf("compute day kpi: %w", err)
	}
	return DayKPI{
		Date:         dateStr,
		Amount:       model.CentsToFloat(amountCents),
		AmountCents:  amountCents,
		EntriesCount: cnt,
	}, nil
}

func (s *Service) computeOrdersSummary(ctx context.Context, userID int64, profileID *int64) (OrdersSummary, error) {
	today := time.Now().Format("2006-01-02")
	var sum OrdersSummary
	var err error
	if profileID != nil && *profileID > 0 {
		err = s.db.QueryRowContext(ctx, `
			SELECT
				COALESCE(SUM(CASE WHEN o.status IN ('new','in_progress') THEN 1 ELSE 0 END), 0),
				COALESCE(SUM(CASE WHEN o.status = 'pending' THEN 1 ELSE 0 END), 0),
				COALESCE(SUM(CASE WHEN o.deadline IS NOT NULL AND o.deadline != '' AND o.deadline < ? AND o.status IN ('new','in_progress','pending') THEN 1 ELSE 0 END), 0),
				COALESCE(SUM(CASE WHEN o.status = 'completed' THEN 1 ELSE 0 END), 0)
			FROM orders o
			JOIN work_profiles wp ON wp.id = o.profile_id
			WHERE wp.user_id = ? AND o.profile_id = ?
		`, today, userID, *profileID).Scan(&sum.ActiveCount, &sum.PendingCount, &sum.OverdueCount, &sum.CompletedCount)
	} else {
		err = s.db.QueryRowContext(ctx, `
			SELECT
				COALESCE(SUM(CASE WHEN o.status IN ('new','in_progress') THEN 1 ELSE 0 END), 0),
				COALESCE(SUM(CASE WHEN o.status = 'pending' THEN 1 ELSE 0 END), 0),
				COALESCE(SUM(CASE WHEN o.deadline IS NOT NULL AND o.deadline != '' AND o.deadline < ? AND o.status IN ('new','in_progress','pending') THEN 1 ELSE 0 END), 0),
				COALESCE(SUM(CASE WHEN o.status = 'completed' THEN 1 ELSE 0 END), 0)
			FROM orders o
			JOIN work_profiles wp ON wp.id = o.profile_id
			WHERE wp.user_id = ?
		`, today, userID).Scan(&sum.ActiveCount, &sum.PendingCount, &sum.OverdueCount, &sum.CompletedCount)
	}
	if err != nil {
		return OrdersSummary{}, fmt.Errorf("orders summary: %w", err)
	}
	return sum, nil
}

func (s *Service) computePeriodStats(ctx context.Context, userID int64, selectedYM, fromMonth, toMonth string, profileID *int64) (PeriodStats, error) {
	var err error
	if strings.TrimSpace(toMonth) == "" {
		toMonth = selectedYM
	} else {
		_, _, toMonth, err = model.MonthBounds(toMonth)
		if err != nil {
			return PeriodStats{}, err
		}
	}
	toTime, err := time.Parse("2006-01", toMonth)
	if err != nil {
		return PeriodStats{}, err
	}
	if strings.TrimSpace(fromMonth) == "" {
		fromMonth = toTime.AddDate(0, -5, 0).Format("2006-01")
	} else {
		_, _, fromMonth, err = model.MonthBounds(fromMonth)
		if err != nil {
			return PeriodStats{}, err
		}
	}
	fromTime, err := time.Parse("2006-01", fromMonth)
	if err != nil {
		return PeriodStats{}, err
	}
	if fromTime.After(toTime) {
		return PeriodStats{}, model.NewValidationError("начало периода не может быть позже окончания")
	}
	monthsCount := (toTime.Year()-fromTime.Year())*12 + int(toTime.Month()-fromTime.Month()) + 1
	if monthsCount > 24 {
		return PeriodStats{}, model.NewValidationError("максимальный период статистики — 24 месяца")
	}

	multiYear := fromTime.Year() != toTime.Year()
	points := make([]MonthPoint, 0, monthsCount)
	var sumWorks, sumSalary, sumAccruals, sumTotal int64
	for cur := fromTime; !cur.After(toTime); cur = cur.AddDate(0, 1, 0) {
		ym := cur.Format("2006-01")
		t, err := s.computeMonthTotals(ctx, userID, ym, profileID)
		if err != nil {
			return PeriodStats{}, err
		}
		label := ruShortMonths[int(cur.Month())]
		if multiYear {
			label = fmt.Sprintf("%s %02d", label, cur.Year()%100)
		}
		points = append(points, MonthPoint{
			YearMonth:     ym,
			Label:         label,
			Works:         t.Works,
			WorksCents:    t.WorksCents,
			Salary:        t.Salary,
			SalaryCents:   t.SalaryCents,
			Accruals:      t.Accruals,
			AccrualsCents: t.AccrualsCents,
			Total:         t.Total,
			TotalCents:    t.TotalCents,
		})
		sumWorks += t.WorksCents
		sumSalary += t.SalaryCents
		sumAccruals += t.AccrualsCents
		sumTotal += t.TotalCents
	}
	avgCents := int64(0)
	if monthsCount > 0 {
		avgCents = int64(math.Round(float64(sumTotal) / float64(monthsCount)))
	}
	return PeriodStats{
		FromMonth:     fromMonth,
		ToMonth:       toMonth,
		MonthsCount:   monthsCount,
		Works:         model.CentsToFloat(sumWorks),
		WorksCents:    sumWorks,
		Salary:        model.CentsToFloat(sumSalary),
		SalaryCents:   sumSalary,
		Accruals:      model.CentsToFloat(sumAccruals),
		AccrualsCents: sumAccruals,
		Total:         model.CentsToFloat(sumTotal),
		TotalCents:    sumTotal,
		AvgMonthly:    model.CentsToFloat(avgCents),
		Points:        points,
	}, nil
}

func (s *Service) computeCashflow(ctx context.Context, userID int64, ym, startDate, endDate string, monthTotalCents int64, profileID *int64) (MonthCashflow, error) {
	cf := MonthCashflow{Items: []PayoutFlowItem{}}

	payoutsCurr, err := s.accruals.ListPayouts(ctx, userID, ym, profileID)
	if err != nil {
		return cf, err
	}
	prevYM, err := model.PrevMonth(ym)
	if err != nil {
		return cf, err
	}
	payoutsPrev, err := s.accruals.ListPayouts(ctx, userID, prevYM, profileID)
	if err != nil {
		return cf, err
	}

	// Paid work entries and accruals grouped by profile for deduplicated earned_received.
	paidItemsByProfile := map[int64]int64{}
	pwRows, err := s.db.QueryContext(ctx, `
		SELECT we.profile_id, COALESCE(SUM(we.total_cents), 0)
		FROM work_entries we
		JOIN work_profiles wp ON wp.id = we.profile_id
		WHERE wp.user_id = ? AND we.is_paid = 1 AND we.work_date >= ? AND we.work_date <= ?
		  AND (? = 0 OR we.profile_id = ?)
		GROUP BY we.profile_id
	`, userID, startDate, endDate, optProfileID(profileID), optProfileID(profileID))
	if err != nil {
		return cf, fmt.Errorf("sum paid works by profile: %w", err)
	}
	for pwRows.Next() {
		var pid, cents int64
		if err := pwRows.Scan(&pid, &cents); err == nil {
			paidItemsByProfile[pid] += cents
		}
	}
	pwRows.Close()

	paRows, err := s.db.QueryContext(ctx, `
		SELECT ma.profile_id, COALESCE(SUM(ma.amount_cents), 0)
		FROM monthly_accruals ma
		JOIN work_profiles wp ON wp.id = ma.profile_id
		WHERE wp.user_id = ? AND ma.is_paid = 1 AND ma.year_month = ?
		  AND (? = 0 OR ma.profile_id = ?)
		GROUP BY ma.profile_id
	`, userID, ym, optProfileID(profileID), optProfileID(profileID))
	if err != nil {
		return cf, fmt.Errorf("sum paid accruals by profile: %w", err)
	}
	for paRows.Next() {
		var pid, cents int64
		if err := paRows.Scan(&pid, &cents); err == nil {
			paidItemsByProfile[pid] += cents
		}
	}
	paRows.Close()

	confirmedFinalByProfile := map[int64]bool{}
	confirmedPayoutsByProfile := map[int64]int64{}
	var nextPayoutDate string
	var nextPayoutCents int64
	for _, po := range payoutsCurr {
		if po.Status == accruals.PayoutStatusConfirmed {
			confirmedPayoutsByProfile[po.ProfileID] += po.ActualCents
			if po.Kind == accruals.PayoutKindFinal {
				confirmedFinalByProfile[po.ProfileID] = true
			}
		} else if po.ExpectedDate > endDate {
			nextPayoutCents += po.PlannedCents
			if nextPayoutDate == "" || po.ExpectedDate < nextPayoutDate {
				nextPayoutDate = po.ExpectedDate
			}
		}
	}

	var earnedReceivedCents int64
	for pid, cents := range confirmedPayoutsByProfile {
		earnedReceivedCents += cents
		// When final payout for a profile is confirmed, it covers that profile's works/accruals.
		if confirmedFinalByProfile[pid] {
			delete(paidItemsByProfile, pid)
		}
	}
	for _, cents := range paidItemsByProfile {
		earnedReceivedCents += cents
	}
	earnedRemainingCents := monthTotalCents - earnedReceivedCents
	if earnedRemainingCents < 0 {
		earnedRemainingCents = 0
	}
	cf.EarnedReceived = model.CentsToFloat(earnedReceivedCents)
	cf.EarnedRemaining = model.CentsToFloat(earnedRemainingCents)
	if nextPayoutDate != "" {
		cf.NextPayoutDate = nextPayoutDate
		cf.NextPayoutAmount = model.CentsToFloat(nextPayoutCents)
	}

	// Collect payouts actually received or expected inside calendar month ym (including from prevYM).
	var recvInMonth, expInMonth, prevRecv, prevExp int64
	allPayouts := make([]accruals.SalaryPayout, 0, len(payoutsPrev)+len(payoutsCurr))
	allPayouts = append(allPayouts, payoutsPrev...)
	allPayouts = append(allPayouts, payoutsCurr...)
	for _, po := range allPayouts {
		if po.Status == accruals.PayoutStatusConfirmed && po.PaidDate >= startDate && po.PaidDate <= endDate {
			cf.Items = append(cf.Items, PayoutFlowItem{
				ProfileID:   po.ProfileID,
				ProfileName: po.ProfileName,
				Currency:    po.Currency,
				ForMonth:    po.YearMonth,
				Kind:        po.Kind,
				Status:      po.Status,
				Date:        po.PaidDate,
				Amount:      po.ActualAmount,
				AmountCents: po.ActualCents,
			})
			recvInMonth += po.ActualCents
			if po.YearMonth != ym {
				prevRecv += po.ActualCents
			}
		} else if po.Status == accruals.PayoutStatusPending && po.ExpectedDate >= startDate && po.ExpectedDate <= endDate && po.PlannedCents > 0 {
			cf.Items = append(cf.Items, PayoutFlowItem{
				ProfileID:   po.ProfileID,
				ProfileName: po.ProfileName,
				Currency:    po.Currency,
				ForMonth:    po.YearMonth,
				Kind:        po.Kind,
				Status:      po.Status,
				Date:        po.ExpectedDate,
				Amount:      po.PlannedAmount,
				AmountCents: po.PlannedCents,
			})
			expInMonth += po.PlannedCents
			if po.YearMonth != ym {
				prevExp += po.PlannedCents
			}
		}
	}
	sort.Slice(cf.Items, func(i, j int) bool {
		if cf.Items[i].Date != cf.Items[j].Date {
			return cf.Items[i].Date < cf.Items[j].Date
		}
		return cf.Items[i].ForMonth < cf.Items[j].ForMonth
	})

	cf.ReceivedInMonth = model.CentsToFloat(recvInMonth)
	cf.ExpectedInMonth = model.CentsToFloat(expInMonth)
	cf.FromPrevReceived = model.CentsToFloat(prevRecv)
	cf.FromPrevExpected = model.CentsToFloat(prevExp)
	return cf, nil
}

func optProfileID(profileID *int64) int64 {
	if profileID == nil || *profileID <= 0 {
		return 0
	}
	return *profileID
}

func (s *Service) computeProfileDistribution(ctx context.Context, userID int64, ym, startDate, endDate string, grandTotalCents int64) ([]ProfileShare, error) {
	salaries, _, err := s.accruals.ListProfileSalaries(ctx, userID, ym, nil)
	if err != nil {
		return nil, err
	}
	salMap := map[int64]int64{}
	for _, st := range salaries {
		if st.SalaryCounted {
			salMap[st.ProfileID] = st.EffectiveCents
		}
	}

	closedList, err := s.accruals.ListClosedMonths(ctx, userID, ym, nil)
	if err != nil {
		return nil, err
	}
	closedMap := map[int64]bool{}
	for _, cm := range closedList {
		closedMap[cm.ProfileID] = true
	}

	rows, err := s.db.QueryContext(ctx, `
		SELECT wp.id, wp.name,
		       COALESCE(NULLIF(json_extract(ps.payment_rules_json, '$.currency'), ''), 'BYN'),
		       COALESCE((SELECT SUM(we.total_cents) FROM work_entries we WHERE we.profile_id = wp.id AND we.work_date >= ? AND we.work_date <= ?), 0),
		       COALESCE((SELECT COUNT(1) FROM work_entries we WHERE we.profile_id = wp.id AND we.work_date >= ? AND we.work_date <= ?), 0),
		       COALESCE((SELECT SUM(ma.amount_cents) FROM monthly_accruals ma WHERE ma.profile_id = wp.id AND ma.year_month = ?), 0),
		       COALESCE((SELECT COUNT(1) FROM orders o WHERE o.profile_id = wp.id AND o.status IN ('new','in_progress','pending')), 0)
		FROM work_profiles wp
		LEFT JOIN profile_settings ps ON ps.profile_id = wp.id
		WHERE wp.user_id = ? AND wp.is_archived = 0
		ORDER BY wp.sort_order ASC, wp.id ASC
	`, startDate, endDate, startDate, endDate, ym, userID)
	if err != nil {
		return nil, fmt.Errorf("profile distribution: %w", err)
	}
	defer rows.Close()

	result := []ProfileShare{}
	for rows.Next() {
		var ps ProfileShare
		var worksCents, accCents int64
		if err := rows.Scan(&ps.ProfileID, &ps.ProfileName, &ps.Currency, &worksCents, &ps.EntriesCount, &accCents, &ps.ActiveOrdersCount); err != nil {
			return nil, err
		}
		salCents := salMap[ps.ProfileID]
		ps.Works = model.CentsToFloat(worksCents)
		ps.Salary = model.CentsToFloat(salCents)
		ps.Accruals = model.CentsToFloat(accCents)
		ps.TotalCents = worksCents + salCents + accCents
		ps.Total = model.CentsToFloat(ps.TotalCents)
		ps.IsMonthClosed = closedMap[ps.ProfileID]
		if grandTotalCents > 0 {
			ps.SharePercent = math.Round((float64(ps.TotalCents)/float64(grandTotalCents))*1000.0) / 10.0
		}
		result = append(result, ps)
	}
	return result, rows.Err()
}

func (s *Service) computeWorkTypeDistribution(ctx context.Context, userID int64, startDate, endDate string, profileID *int64, worksTotalCents int64) ([]WorkTypeShare, error) {
	var rows *sql.Rows
	var err error
	if profileID != nil && *profileID > 0 {
		rows, err = s.db.QueryContext(ctx, `
			SELECT we.work_type_name, we.unit,
			       COALESCE(SUM(we.quantity), 0),
			       COALESCE(SUM(we.total_cents), 0),
			       COUNT(1)
			FROM work_entries we
			JOIN work_profiles wp ON wp.id = we.profile_id
			WHERE wp.user_id = ? AND we.profile_id = ? AND we.work_date >= ? AND we.work_date <= ?
			GROUP BY we.work_type_name, we.unit
			ORDER BY SUM(we.total_cents) DESC
		`, userID, *profileID, startDate, endDate)
	} else {
		rows, err = s.db.QueryContext(ctx, `
			SELECT we.work_type_name, we.unit,
			       COALESCE(SUM(we.quantity), 0),
			       COALESCE(SUM(we.total_cents), 0),
			       COUNT(1)
			FROM work_entries we
			JOIN work_profiles wp ON wp.id = we.profile_id
			WHERE wp.user_id = ? AND we.work_date >= ? AND we.work_date <= ?
			GROUP BY we.work_type_name, we.unit
			ORDER BY SUM(we.total_cents) DESC
		`, userID, startDate, endDate)
	}
	if err != nil {
		return nil, fmt.Errorf("work type distribution: %w", err)
	}
	defer rows.Close()

	result := []WorkTypeShare{}
	for rows.Next() {
		var w WorkTypeShare
		if err := rows.Scan(&w.WorkTypeName, &w.Unit, &w.TotalQuantity, &w.TotalCents, &w.EntriesCount); err != nil {
			return nil, err
		}
		w.Total = model.CentsToFloat(w.TotalCents)
		if w.TotalQuantity > 0 {
			w.AvgUnitPrice = math.Round((float64(w.TotalCents) / w.TotalQuantity)) / 100.0
		}
		if worksTotalCents > 0 {
			w.SharePercent = math.Round((float64(w.TotalCents)/float64(worksTotalCents))*1000.0) / 10.0
		}
		result = append(result, w)
	}
	return result, rows.Err()
}
