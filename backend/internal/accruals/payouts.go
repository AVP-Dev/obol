package accruals

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/avpdev/obol/internal/model"
)

const (
	PayoutKindAdvance = "advance"
	PayoutKindFinal   = "final"

	PayoutStatusPending   = "pending"
	PayoutStatusConfirmed = "confirmed"
)

type SalaryPayout struct {
	ID            int64   `json:"id,omitempty"`
	ProfileID     int64   `json:"profile_id"`
	ProfileName   string  `json:"profile_name"`
	Currency      string  `json:"currency"`
	YearMonth     string  `json:"year_month"`
	Kind          string  `json:"kind"` // advance | final
	ExpectedDate  string  `json:"expected_date,omitempty"`
	PlannedAmount float64 `json:"planned_amount"`
	PlannedCents  int64   `json:"planned_cents"`
	ActualAmount  float64 `json:"actual_amount"`
	ActualCents   int64   `json:"actual_cents"`
	DiffAmount    float64 `json:"diff_amount"`
	DiffCents     int64   `json:"diff_cents"`
	Status        string  `json:"status"` // pending | confirmed
	PaidDate      string  `json:"paid_date,omitempty"`
	Note          string  `json:"note,omitempty"`
	NotifiedAt    string  `json:"notified_at,omitempty"`
}

type ConfirmPayoutInput struct {
	ProfileID    int64    `json:"profile_id"`
	YearMonth    string   `json:"year_month"`
	Kind         string   `json:"kind"`
	ActualAmount *float64 `json:"actual_amount,omitempty"`
	PaidDate     string   `json:"paid_date,omitempty"`
	Note         string   `json:"note,omitempty"`
}

type payoutRow struct {
	id           int64
	plannedCents int64
	actualCents  int64
	status       string
	paidDate     string
	note         string
	notifiedAt   string
}

func clampDayToMonth(ym string, day int) string {
	if day <= 0 {
		return ""
	}
	t, err := time.Parse("2006-01", ym)
	if err != nil {
		return ""
	}
	lastDay := time.Date(t.Year(), t.Month()+1, 0, 0, 0, 0, 0, time.UTC).Day()
	if day > lastDay {
		day = lastDay
	}
	return fmt.Sprintf("%s-%02d", ym, day)
}

func shiftYearMonth(ym string, deltaMonths int) string {
	t, err := time.Parse("2006-01", ym)
	if err != nil {
		return ym
	}
	return t.AddDate(0, deltaMonths, 0).Format("2006-01")
}

func (s *Service) ListPayouts(ctx context.Context, userID int64, yearMonth string, profileID *int64) ([]SalaryPayout, error) {
	startDate, endDate, ym, err := model.MonthBounds(yearMonth)
	if err != nil {
		return nil, err
	}
	salaries, _, err := s.ListProfileSalaries(ctx, userID, ym, profileID)
	if err != nil {
		return nil, err
	}
	salaryByProfile := map[int64]ProfileSalaryState{}
	for _, st := range salaries {
		salaryByProfile[st.ProfileID] = st
	}

	profs, err := s.profiles.List(ctx, userID, false)
	if err != nil {
		return nil, err
	}

	// Works and additional accruals per profile for the month (only in profile base currency).
	worksByProfile := map[int64]int64{}
	wRows, err := s.db.QueryContext(ctx, `
		SELECT we.profile_id, COALESCE(SUM(we.total_cents), 0)
		FROM work_entries we
		JOIN work_profiles wp ON wp.id = we.profile_id
		LEFT JOIN profile_settings ps ON ps.profile_id = wp.id
		WHERE wp.user_id = ? AND we.work_date >= ? AND we.work_date <= ?
		  AND (we.currency = '' OR UPPER(we.currency) = UPPER(COALESCE(NULLIF(json_extract(ps.payment_rules_json, '$.currency'), ''), 'BYN')))
		GROUP BY we.profile_id
	`, userID, startDate, endDate)
	if err != nil {
		return nil, fmt.Errorf("sum works for payouts: %w", err)
	}
	for wRows.Next() {
		var pid, cents int64
		if err := wRows.Scan(&pid, &cents); err != nil {
			wRows.Close()
			return nil, err
		}
		worksByProfile[pid] = cents
	}
	wRows.Close()

	accrualsByProfile := map[int64]int64{}
	aRows, err := s.db.QueryContext(ctx, `
		SELECT ma.profile_id, COALESCE(SUM(ma.amount_cents), 0)
		FROM monthly_accruals ma
		JOIN work_profiles wp ON wp.id = ma.profile_id
		LEFT JOIN profile_settings ps ON ps.profile_id = wp.id
		WHERE wp.user_id = ? AND ma.year_month = ?
		  AND (ma.currency = '' OR UPPER(ma.currency) = UPPER(COALESCE(NULLIF(json_extract(ps.payment_rules_json, '$.currency'), ''), 'BYN')))
		GROUP BY ma.profile_id
	`, userID, ym)
	if err != nil {
		return nil, fmt.Errorf("sum accruals for payouts: %w", err)
	}
	for aRows.Next() {
		var pid, cents int64
		if err := aRows.Scan(&pid, &cents); err != nil {
			aRows.Close()
			return nil, err
		}
		accrualsByProfile[pid] = cents
	}
	aRows.Close()

	// Existing payout rows.
	saved := map[string]payoutRow{}
	pRows, err := s.db.QueryContext(ctx, `
		SELECT id, profile_id, kind, planned_cents, actual_cents, status, paid_date, note, notified_at
		FROM salary_payouts
		WHERE user_id = ? AND year_month = ?
	`, userID, ym)
	if err != nil {
		return nil, fmt.Errorf("list salary_payouts: %w", err)
	}
	for pRows.Next() {
		var pid int64
		var kind string
		var r payoutRow
		if err := pRows.Scan(&r.id, &pid, &kind, &r.plannedCents, &r.actualCents, &r.status, &r.paidDate, &r.note, &r.notifiedAt); err != nil {
			pRows.Close()
			return nil, err
		}
		saved[fmt.Sprintf("%d:%s", pid, kind)] = r
	}
	pRows.Close()

	out := []SalaryPayout{}
	for _, p := range profs {
		if profileID != nil && *profileID > 0 && p.ID != *profileID {
			continue
		}
		pr := p.Settings.PaymentRules
		if !pr.HasFixedSalary {
			continue
		}
		if pr.AdvanceDay <= 0 && pr.AdvanceAmount <= 0 && pr.SalaryPayDay <= 0 {
			continue
		}

		startDate := strings.TrimSpace(pr.SalaryStartDate)
		advSaved, advHasSaved := saved[fmt.Sprintf("%d:%s", p.ID, PayoutKindAdvance)]
		finSaved, finHasSaved := saved[fmt.Sprintf("%d:%s", p.ID, PayoutKindFinal)]
		advConfirmed := advHasSaved && advSaved.status == PayoutStatusConfirmed
		finConfirmed := finHasSaved && finSaved.status == PayoutStatusConfirmed

		// Do not generate payouts for months strictly before salary_start_date
		// (unless a payout was already confirmed manually).
		if len(startDate) >= 7 && ym < startDate[:7] && !advConfirmed && !finConfirmed {
			continue
		}

		cur := pr.Currency
		if cur == "" {
			cur = "BYN"
		}
		var advanceDeductCents int64

		if pr.AdvanceDay > 0 || pr.AdvanceAmount > 0 {
			advYM := ym
			if pr.AdvanceNextMonth {
				advYM = shiftYearMonth(ym, 1)
			}
			advDate := clampDayToMonth(advYM, pr.AdvanceDay)
			skipAdvance := !advConfirmed && startDate != "" && advDate != "" && advDate <= startDate
			if !skipAdvance {
				plannedCents := model.RoundCents(pr.AdvanceAmount)
				item := SalaryPayout{
					ProfileID:     p.ID,
					ProfileName:   p.Name,
					Currency:      cur,
					YearMonth:     ym,
					Kind:          PayoutKindAdvance,
					ExpectedDate:  advDate,
					PlannedCents:  plannedCents,
					PlannedAmount: model.CentsToFloat(plannedCents),
					Status:        PayoutStatusPending,
				}
				if advHasSaved {
					item.ID = advSaved.id
					item.NotifiedAt = advSaved.notifiedAt
					if advConfirmed {
						if advSaved.plannedCents > 0 {
							item.PlannedCents = advSaved.plannedCents
							item.PlannedAmount = model.CentsToFloat(advSaved.plannedCents)
						}
						item.Status = PayoutStatusConfirmed
						item.ActualCents = advSaved.actualCents
						item.ActualAmount = model.CentsToFloat(advSaved.actualCents)
						item.DiffCents = advSaved.actualCents - item.PlannedCents
						item.DiffAmount = model.CentsToFloat(item.DiffCents)
						item.PaidDate = advSaved.paidDate
						item.Note = advSaved.note
						advanceDeductCents = advSaved.actualCents
					} else {
						advanceDeductCents = plannedCents
					}
				} else {
					advanceDeductCents = plannedCents
				}
				out = append(out, item)
			}
		}

		if pr.SalaryPayDay > 0 {
			st := salaryByProfile[p.ID]
			totalEarned := st.EffectiveCents + worksByProfile[p.ID] + accrualsByProfile[p.ID]
			if !finConfirmed && totalEarned <= 0 {
				continue
			}
			plannedFinal := totalEarned - advanceDeductCents
			if plannedFinal < 0 {
				plannedFinal = 0
			}
			nextYM := shiftYearMonth(ym, 1)
			item := SalaryPayout{
				ProfileID:     p.ID,
				ProfileName:   p.Name,
				Currency:      cur,
				YearMonth:     ym,
				Kind:          PayoutKindFinal,
				ExpectedDate:  clampDayToMonth(nextYM, pr.SalaryPayDay),
				PlannedCents:  plannedFinal,
				PlannedAmount: model.CentsToFloat(plannedFinal),
				Status:        PayoutStatusPending,
			}
			if finHasSaved {
				item.ID = finSaved.id
				item.NotifiedAt = finSaved.notifiedAt
				if finConfirmed {
					if finSaved.plannedCents > 0 {
						item.PlannedCents = finSaved.plannedCents
						item.PlannedAmount = model.CentsToFloat(finSaved.plannedCents)
					}
					item.Status = PayoutStatusConfirmed
					item.ActualCents = finSaved.actualCents
					item.ActualAmount = model.CentsToFloat(finSaved.actualCents)
					item.DiffCents = finSaved.actualCents - item.PlannedCents
					item.DiffAmount = model.CentsToFloat(item.DiffCents)
					item.PaidDate = finSaved.paidDate
					item.Note = finSaved.note
				}
			}
			out = append(out, item)
		}
	}
	return out, nil
}

func (s *Service) ConfirmPayout(ctx context.Context, userID int64, input ConfirmPayoutInput) (*SalaryPayout, error) {
	if err := s.profiles.VerifyOwnership(ctx, userID, input.ProfileID); err != nil {
		return nil, err
	}
	_, _, ym, err := model.MonthBounds(input.YearMonth)
	if err != nil {
		return nil, err
	}
	if input.Kind != PayoutKindAdvance && input.Kind != PayoutKindFinal {
		return nil, fmt.Errorf("%w: kind must be advance or final", model.ErrValidation)
	}
	paidDate := strings.TrimSpace(input.PaidDate)
	if paidDate == "" {
		paidDate = time.Now().Format("2006-01-02")
	} else if _, err := time.Parse("2006-01-02", paidDate); err != nil {
		return nil, fmt.Errorf("%w: invalid paid_date", model.ErrValidation)
	}
	note := strings.TrimSpace(input.Note)

	payouts, err := s.ListPayouts(ctx, userID, ym, &input.ProfileID)
	if err != nil {
		return nil, err
	}
	var plannedCents int64
	for _, po := range payouts {
		if po.Kind == input.Kind {
			plannedCents = po.PlannedCents
			break
		}
	}
	actualCents := plannedCents
	if input.ActualAmount != nil {
		if *input.ActualAmount < 0 {
			return nil, fmt.Errorf("%w: actual_amount must be >= 0", model.ErrValidation)
		}
		actualCents = model.RoundCents(*input.ActualAmount)
	}

	_, err = s.db.ExecContext(ctx, `
		INSERT INTO salary_payouts (user_id, profile_id, year_month, kind, planned_cents, actual_cents, status, paid_date, note)
		VALUES (?, ?, ?, ?, ?, ?, 'confirmed', ?, ?)
		ON CONFLICT(profile_id, year_month, kind) DO UPDATE SET
			planned_cents = excluded.planned_cents,
			actual_cents = excluded.actual_cents,
			status = 'confirmed',
			paid_date = excluded.paid_date,
			note = excluded.note,
			updated_at = strftime('%Y-%m-%dT%H:%M:%SZ', 'now')
	`, userID, input.ProfileID, ym, input.Kind, plannedCents, actualCents, paidDate, note)
	if err != nil {
		return nil, fmt.Errorf("confirm payout: %w", err)
	}

	updated, err := s.ListPayouts(ctx, userID, ym, &input.ProfileID)
	if err != nil {
		return nil, err
	}
	for i := range updated {
		if updated[i].Kind == input.Kind {
			return &updated[i], nil
		}
	}
	return nil, errors.New("confirmed payout not found")
}

func (s *Service) ResetPayout(ctx context.Context, userID, profileID int64, yearMonth, kind string) error {
	if err := s.profiles.VerifyOwnership(ctx, userID, profileID); err != nil {
		return err
	}
	_, _, ym, err := model.MonthBounds(yearMonth)
	if err != nil {
		return err
	}
	_, err = s.db.ExecContext(ctx, `
		UPDATE salary_payouts
		SET status = 'pending', actual_cents = 0, paid_date = '', note = '',
		    updated_at = strftime('%Y-%m-%dT%H:%M:%SZ', 'now')
		WHERE user_id = ? AND profile_id = ? AND year_month = ? AND kind = ?
	`, userID, profileID, ym, kind)
	return err
}

func (s *Service) MarkPayoutNotified(ctx context.Context, userID, profileID int64, ym, kind string, plannedCents int64) error {
	nowStr := time.Now().UTC().Format("2006-01-02T15:04:05Z")
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO salary_payouts (user_id, profile_id, year_month, kind, planned_cents, status, notified_at)
		VALUES (?, ?, ?, ?, ?, 'pending', ?)
		ON CONFLICT(profile_id, year_month, kind) DO UPDATE SET
			notified_at = CASE WHEN salary_payouts.notified_at = '' THEN excluded.notified_at ELSE salary_payouts.notified_at END,
			updated_at = strftime('%Y-%m-%dT%H:%M:%SZ', 'now')
	`, userID, profileID, ym, kind, plannedCents, nowStr)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	return nil
}
