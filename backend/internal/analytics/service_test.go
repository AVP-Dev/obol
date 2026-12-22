package analytics

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/avpdev/obol/internal/accruals"
	"github.com/avpdev/obol/internal/catalog"
	"github.com/avpdev/obol/internal/db"
	"github.com/avpdev/obol/internal/profiles"
	"github.com/avpdev/obol/internal/timesheet"
)

func setupTestAnalytics(t *testing.T) (*Service, *profiles.Service, *accruals.Service, *catalog.Service, *timesheet.Service, int64) {
	t.Helper()
	conn, err := db.Open(filepath.Join(t.TempDir(), "analytics.sqlite"))
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	res, err := conn.Exec(`INSERT INTO users (username, password_hash) VALUES ('owner', 'x')`)
	if err != nil {
		t.Fatalf("insert user: %v", err)
	}
	userID, _ := res.LastInsertId()
	profSvc := profiles.NewService(conn)
	accSvc := accruals.NewService(conn, profSvc)
	catSvc := catalog.NewService(conn, profSvc)
	tsSvc := timesheet.NewService(conn, profSvc, accSvc)
	return NewService(conn, profSvc, accSvc), profSvc, accSvc, catSvc, tsSvc, userID
}

func floatPtr(v float64) *float64 { return &v }

func TestCashflowCrossMonthAndNoDoubleCount(t *testing.T) {
	svc, profSvc, accSvc, catSvc, tsSvc, userID := setupTestAnalytics(t)
	ctx := context.Background()

	// Profile 1: fixed salary 1000, advance 400 (same month day 15), final paid next month day 5.
	p1Cfg := profiles.DefaultSettings()
	p1Cfg.PaymentRules.HasFixedSalary = true
	p1Cfg.PaymentRules.Currency = "BYN"
	p1Cfg.PaymentRules.AdvanceDay = 15
	p1Cfg.PaymentRules.AdvanceAmount = 400
	p1Cfg.PaymentRules.SalaryPayDay = 5
	p1, err := profSvc.Create(ctx, userID, profiles.UpsertInput{Name: "Работа", Settings: &p1Cfg})
	if err != nil {
		t.Fatalf("create p1: %v", err)
	}
	if err := accSvc.UpsertSalarySetting(ctx, userID, accruals.SalarySettingInput{
		ProfileID: p1.ID, BaseSalary: 1000, AutoAccrue: true,
	}); err != nil {
		t.Fatalf("upsert salary: %v", err)
	}

	// Profile 2: freelance without fixed salary (to ensure "all" profiles view does not double-count p1).
	p2Cfg := profiles.DefaultSettings()
	p2Cfg.PaymentRules.HasFixedSalary = false
	p2Cfg.PaymentRules.Currency = "BYN"
	p2, err := profSvc.Create(ctx, userID, profiles.UpsertInput{Name: "Фриланс", Settings: &p2Cfg})
	if err != nil {
		t.Fatalf("create p2: %v", err)
	}

	wt1, err := catSvc.Create(ctx, userID, catalog.UpsertInput{ProfileID: p1.ID, Name: "Монтаж", Unit: "шт", UnitPrice: floatPtr(200), Currency: "BYN"})
	if err != nil {
		t.Fatalf("create wt1: %v", err)
	}
	we1, err := tsSvc.Create(ctx, userID, timesheet.CreateInput{ProfileID: p1.ID, WorkTypeID: wt1.ID, WorkDate: "2026-12-10", Quantity: 1})
	if err != nil {
		t.Fatalf("create we1: %v", err)
	}
	if _, err := tsSvc.SetPaid(ctx, userID, we1.ID, true); err != nil {
		t.Fatalf("mark we1 paid: %v", err)
	}

	wt2, err := catSvc.Create(ctx, userID, catalog.UpsertInput{ProfileID: p2.ID, Name: "Правки", Unit: "ч", UnitPrice: floatPtr(50), Currency: "BYN"})
	if err != nil {
		t.Fatalf("create wt2: %v", err)
	}
	we2, err := tsSvc.Create(ctx, userID, timesheet.CreateInput{ProfileID: p2.ID, WorkTypeID: wt2.ID, WorkDate: "2026-12-12", Quantity: 2})
	if err != nil {
		t.Fatalf("create we2: %v", err)
	}
	if _, err := tsSvc.SetPaid(ctx, userID, we2.ID, true); err != nil {
		t.Fatalf("mark we2 paid: %v", err)
	}

	// Confirm December advance (400) on 2026-12-15.
	if _, err := accSvc.ConfirmPayout(ctx, userID, accruals.ConfirmPayoutInput{
		ProfileID: p1.ID, YearMonth: "2026-12", Kind: accruals.PayoutKindAdvance, ActualAmount: floatPtr(400), PaidDate: "2026-12-15",
	}); err != nil {
		t.Fatalf("confirm advance: %v", err)
	}

	// Before final is confirmed: January 2027 must see pending final payout from December (1000+200-400 = 800) on 2027-01-05.
	janBefore, err := svc.GetDashboard(ctx, userID, "2027-01", "", "2027-01-02", "", "", nil)
	if err != nil {
		t.Fatalf("jan dashboard before: %v", err)
	}
	if janBefore.Cashflow.FromPrevExpected != 800 {
		t.Fatalf("expected from_prev_expected=800 in Jan, got %v", janBefore.Cashflow.FromPrevExpected)
	}
	if janBefore.Cashflow.ExpectedInMonth < 800 {
		t.Fatalf("expected expected_in_month>=800 in Jan, got %v", janBefore.Cashflow.ExpectedInMonth)
	}

	// Confirm December final payout (800) on 2027-01-05.
	if _, err := accSvc.ConfirmPayout(ctx, userID, accruals.ConfirmPayoutInput{
		ProfileID: p1.ID, YearMonth: "2026-12", Kind: accruals.PayoutKindFinal, ActualAmount: floatPtr(800), PaidDate: "2027-01-05",
	}); err != nil {
		t.Fatalf("confirm final: %v", err)
	}

	// December "all" profiles earned_received MUST be 400 (adv) + 800 (final) + 100 (p2 paid work) = 1300 (NOT 1500 double-counting p1's we1=200!).
	decAfter, err := svc.GetDashboard(ctx, userID, "2026-12", "", "2026-12-22", "", "", nil)
	if err != nil {
		t.Fatalf("dec dashboard after: %v", err)
	}
	if decAfter.Totals.Total != 1300 {
		t.Fatalf("expected dec total=1300, got %v", decAfter.Totals.Total)
	}
	if decAfter.Cashflow.EarnedReceived != 1300 || decAfter.Cashflow.EarnedRemaining != 0 {
		t.Fatalf("expected earned_received=1300 remaining=0 (no double-count), got received=%v remaining=%v",
			decAfter.Cashflow.EarnedReceived, decAfter.Cashflow.EarnedRemaining)
	}

	// January 2027 must now show 800 received from December.
	janAfter, err := svc.GetDashboard(ctx, userID, "2027-01", "", "2027-01-10", "", "", nil)
	if err != nil {
		t.Fatalf("jan dashboard after: %v", err)
	}
	if janAfter.Cashflow.FromPrevReceived != 800 {
		t.Fatalf("expected from_prev_received=800 in Jan, got %v", janAfter.Cashflow.FromPrevReceived)
	}
}

func TestPeriodStatsCustomRangeAndValidation(t *testing.T) {
	svc, profSvc, _, catSvc, tsSvc, userID := setupTestAnalytics(t)
	ctx := context.Background()

	pCfg := profiles.DefaultSettings()
	pCfg.PaymentRules.Currency = "USD"
	p, err := profSvc.Create(ctx, userID, profiles.UpsertInput{Name: "Dev", Settings: &pCfg})
	if err != nil {
		t.Fatalf("create profile: %v", err)
	}
	wt, err := catSvc.Create(ctx, userID, catalog.UpsertInput{ProfileID: p.ID, Name: "API", Unit: "h", UnitPrice: floatPtr(100), Currency: "USD"})
	if err != nil {
		t.Fatalf("create wt: %v", err)
	}
	if _, err := tsSvc.Create(ctx, userID, timesheet.CreateInput{ProfileID: p.ID, WorkTypeID: wt.ID, WorkDate: "2025-12-10", Quantity: 2}); err != nil {
		t.Fatalf("create Dec 25 entry: %v", err)
	}
	if _, err := tsSvc.Create(ctx, userID, timesheet.CreateInput{ProfileID: p.ID, WorkTypeID: wt.ID, WorkDate: "2026-02-15", Quantity: 4}); err != nil {
		t.Fatalf("create Feb 26 entry: %v", err)
	}

	resp, err := svc.GetDashboard(ctx, userID, "2026-02", "", "2026-02-15", "2025-12", "2026-02", &p.ID)
	if err != nil {
		t.Fatalf("GetDashboard custom period: %v", err)
	}
	ps := resp.PeriodStats
	if ps.MonthsCount != 3 || ps.Total != 600 || ps.AvgMonthly != 200 {
		t.Fatalf("unexpected period stats: %+v", ps)
	}
	if ps.Points[0].Label != "Дек 25" || ps.Points[2].Label != "Фев 26" {
		t.Fatalf("expected multi-year labels Дек 25..Фев 26, got %q..%q", ps.Points[0].Label, ps.Points[2].Label)
	}

	if _, err := svc.GetDashboard(ctx, userID, "2026-02", "", "2026-02-15", "2026-05", "2026-01", &p.ID); err == nil {
		t.Fatalf("expected validation error when from_month > to_month")
	}
	if _, err := svc.GetDashboard(ctx, userID, "2026-02", "", "2026-02-15", "2024-01", "2026-02", &p.ID); err == nil {
		t.Fatalf("expected validation error when range exceeds 24 months")
	}
}
