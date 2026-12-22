package accruals

import (
	"testing"

	"github.com/avpdev/obol/internal/profiles"
)

func TestSalaryPayoutsPlanConfirmReset(t *testing.T) {
	svc, psvc, userID, ctx := newCalendarTestService(t)

	prof := makeSalaryProfile(t, ctx, psvc, svc, userID, func(pr *profiles.PaymentRules) {
		pr.AdvanceDay = 20
		pr.AdvanceAmount = 500
		pr.SalaryPayDay = 5
	}, 2000)

	payouts, err := svc.ListPayouts(ctx, userID, "2026-11", &prof.ID)
	if err != nil {
		t.Fatalf("ListPayouts: %v", err)
	}
	if len(payouts) != 2 {
		t.Fatalf("expected 2 payouts (advance + final), got %d", len(payouts))
	}
	adv, fin := payouts[0], payouts[1]
	if adv.Kind != PayoutKindAdvance || adv.PlannedAmount != 500 || adv.ExpectedDate != "2026-11-20" {
		t.Fatalf("unexpected advance payout: %+v", adv)
	}
	if fin.Kind != PayoutKindFinal || fin.PlannedAmount != 1500 || fin.ExpectedDate != "2026-12-05" {
		t.Fatalf("unexpected final payout: %+v", fin)
	}

	// Confirm advance with a lower actual amount (450 instead of 500) -> diff -50, final adjusts to 1550.
	actual := 450.0
	confirmed, err := svc.ConfirmPayout(ctx, userID, ConfirmPayoutInput{
		ProfileID:    prof.ID,
		YearMonth:    "2026-11",
		Kind:         PayoutKindAdvance,
		ActualAmount: &actual,
		PaidDate:     "2026-11-20",
		Note:         "удержание",
	})
	if err != nil {
		t.Fatalf("ConfirmPayout: %v", err)
	}
	if confirmed.Status != PayoutStatusConfirmed || confirmed.DiffAmount != -50 || confirmed.Note != "удержание" {
		t.Fatalf("unexpected confirmed payout: %+v", confirmed)
	}

	payoutsAfter, err := svc.ListPayouts(ctx, userID, "2026-11", &prof.ID)
	if err != nil {
		t.Fatalf("ListPayouts after confirm: %v", err)
	}
	if payoutsAfter[1].PlannedAmount != 1550 {
		t.Fatalf("expected final planned_amount to adjust to 1550, got %v", payoutsAfter[1].PlannedAmount)
	}

	if err := svc.ResetPayout(ctx, userID, prof.ID, "2026-11", PayoutKindAdvance); err != nil {
		t.Fatalf("ResetPayout: %v", err)
	}
	payoutsReset, err := svc.ListPayouts(ctx, userID, "2026-11", &prof.ID)
	if err != nil {
		t.Fatalf("ListPayouts after reset: %v", err)
	}
	if payoutsReset[0].Status != PayoutStatusPending || payoutsReset[1].PlannedAmount != 1500 {
		t.Fatalf("expected reset to pending and final back to 1500, got %+v", payoutsReset)
	}
}

func TestSalaryPayoutsRespectSalaryStartDate(t *testing.T) {
	svc, psvc, userID, ctx := newCalendarTestService(t)

	prof := makeSalaryProfile(t, ctx, psvc, svc, userID, func(pr *profiles.PaymentRules) {
		pr.AdvanceDay = 15
		pr.AdvanceAmount = 500
		pr.SalaryPayDay = 5
		pr.SalaryStartDate = "2026-12-16"
	}, 2000)

	// Month before start date: must have 0 payouts.
	novPayouts, err := svc.ListPayouts(ctx, userID, "2026-11", &prof.ID)
	if err != nil {
		t.Fatalf("ListPayouts(2026-11): %v", err)
	}
	if len(novPayouts) != 0 {
		t.Fatalf("expected 0 payouts before salary_start_date, got %+v", novPayouts)
	}

	// Start month where advance day (15) < start date (16): only final payout, no advance.
	decPayouts, err := svc.ListPayouts(ctx, userID, "2026-12", &prof.ID)
	if err != nil {
		t.Fatalf("ListPayouts(2026-12): %v", err)
	}
	if len(decPayouts) != 1 || decPayouts[0].Kind != PayoutKindFinal {
		t.Fatalf("expected only final payout when advance_day <= start_date, got %+v", decPayouts)
	}
}

func TestSalaryPayoutsAdvanceNextMonth(t *testing.T) {
	svc, psvc, userID, ctx := newCalendarTestService(t)

	prof := makeSalaryProfile(t, ctx, psvc, svc, userID, func(pr *profiles.PaymentRules) {
		pr.AdvanceDay = 1
		pr.AdvanceAmount = 500
		pr.AdvanceNextMonth = true
		pr.SalaryPayDay = 17
		pr.SalaryStartDate = "2026-12-12"
	}, 2000)

	// December 2026: both advance (2027-01-01) and final (2027-01-17) are in January, after start date.
	decPayouts, err := svc.ListPayouts(ctx, userID, "2026-12", &prof.ID)
	if err != nil {
		t.Fatalf("ListPayouts(2026-12): %v", err)
	}
	if len(decPayouts) != 2 {
		t.Fatalf("expected 2 payouts (advance + final in Jan), got %+v", decPayouts)
	}
	if decPayouts[0].Kind != PayoutKindAdvance || decPayouts[0].ExpectedDate != "2027-01-01" {
		t.Fatalf("unexpected advance payout: %+v", decPayouts[0])
	}
	if decPayouts[1].Kind != PayoutKindFinal || decPayouts[1].ExpectedDate != "2027-01-17" {
		t.Fatalf("unexpected final payout: %+v", decPayouts[1])
	}
}

func TestSalaryPayoutsIgnoreForeignCurrencyItems(t *testing.T) {
	svc, psvc, userID, ctx := newCalendarTestService(t)

	prof := makeSalaryProfile(t, ctx, psvc, svc, userID, func(pr *profiles.PaymentRules) {
		pr.Currency = "BYN"
		pr.MultiCurrency = true
		pr.AdvanceDay = 15
		pr.AdvanceAmount = 500
		pr.SalaryPayDay = 5
	}, 2000)

	// Same-currency BYN bonus (+300) should be included.
	if _, err := svc.CreateAccrual(ctx, userID, AccrualInput{
		ProfileID:   prof.ID,
		YearMonth:   "2026-11",
		AccrualType: TypeBonus,
		Title:       "BYN bonus",
		Amount:      300,
		Currency:    "BYN",
		AccrualDate: "2026-11-10",
	}); err != nil {
		t.Fatalf("CreateAccrual BYN: %v", err)
	}
	// Foreign-currency USD bonus (+1000) must NOT be mixed 1:1 into BYN payout.
	if _, err := svc.CreateAccrual(ctx, userID, AccrualInput{
		ProfileID:   prof.ID,
		YearMonth:   "2026-11",
		AccrualType: TypeBonus,
		Title:       "USD bonus",
		Amount:      1000,
		Currency:    "USD",
		AccrualDate: "2026-11-12",
	}); err != nil {
		t.Fatalf("CreateAccrual USD: %v", err)
	}

	payouts, err := svc.ListPayouts(ctx, userID, "2026-11", &prof.ID)
	if err != nil {
		t.Fatalf("ListPayouts: %v", err)
	}
	if len(payouts) != 2 {
		t.Fatalf("expected 2 payouts, got %d", len(payouts))
	}
	// Expected final: 2000 (salary) + 300 (BYN bonus) - 500 (advance) = 1800 BYN.
	if payouts[1].PlannedAmount != 1800 {
		t.Fatalf("expected final planned_amount 1800 BYN (excluding USD bonus), got %v", payouts[1].PlannedAmount)
	}
}
