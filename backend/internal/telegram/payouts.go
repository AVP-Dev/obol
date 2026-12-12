package telegram

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/avpdev/obol/internal/accruals"
)

type payoutNotifyCandidate struct {
	userID    int64
	profileID int64
	chatID    int64
	dmEnabled int
}

// CheckAndNotifyPayouts sends a confirmation prompt the day after advance_day (current month)
// or salary_pay_day (previous month) if the payout is still pending and not yet notified.
func (b *Bot) CheckAndNotifyPayouts(ctx context.Context, api API, now time.Time) (int, error) {
	notifyChatStr, _ := b.settings.GetAppSetting(ctx, "telegram_notify_chat_id", "")
	notifyThreadStr, _ := b.settings.GetAppSetting(ctx, "telegram_notify_thread_id", "")
	linkThreadStr, _ := b.settings.GetAppSetting(ctx, "telegram_link_thread_id", "")
	groupChatID, _ := strconv.ParseInt(strings.TrimSpace(notifyChatStr), 10, 64)
	groupThreadID, _ := strconv.ParseInt(strings.TrimSpace(notifyThreadStr), 10, 64)
	linkThreadID, _ := strconv.ParseInt(strings.TrimSpace(linkThreadStr), 10, 64)

	rows, err := b.db.QueryContext(ctx, `
		SELECT DISTINCT wp.user_id, wp.id,
		       COALESCE(tl.telegram_chat_id, 0), COALESCE(tl.notifications_enabled, 1)
		FROM work_profiles wp
		LEFT JOIN telegram_links tl ON tl.user_id = wp.user_id
		LEFT JOIN profile_settings ps ON ps.profile_id = wp.id
		WHERE wp.is_archived = 0
		  AND COALESCE(json_extract(ps.payment_rules_json, '$.has_fixed_salary'), 0) = 1
		  AND (
		      COALESCE(json_extract(ps.payment_rules_json, '$.advance_day'), 0) > 0
		      OR COALESCE(json_extract(ps.payment_rules_json, '$.salary_pay_day'), 0) > 0
		  )
	`)
	if err != nil {
		return 0, err
	}
	defer rows.Close()

	var cands []payoutNotifyCandidate
	for rows.Next() {
		var c payoutNotifyCandidate
		if err := rows.Scan(&c.userID, &c.profileID, &c.chatID, &c.dmEnabled); err != nil {
			return 0, err
		}
		cands = append(cands, c)
	}
	if err := rows.Err(); err != nil {
		return 0, err
	}

	today := now.Format("2006-01-02")
	curYM := now.Format("2006-01")
	prevYM := now.AddDate(0, -1, 0).Format("2006-01")
	sent := 0

	for _, c := range cands {
		targetAPI := api
		targetChat := c.chatID
		if groupChatID != 0 {
			targetChat = groupChatID
			tid := groupThreadID
			if tid == 0 {
				tid = linkThreadID
			}
			if tid > 0 {
				targetAPI = topicScopedAPI{base: api, chatID: targetChat, threadID: tid}
			}
		} else if c.dmEnabled == 0 || targetChat == 0 {
			continue
		}

		for _, ym := range []string{curYM, prevYM} {
			var ov accruals.MonthOverview
			if err := b.backend.CallAsUser(ctx, c.userID, "GET", fmt.Sprintf("/api/accruals?month=%s&profile_id=%d", ym, c.profileID), nil, &ov); err != nil {
				continue
			}
			for _, po := range ov.Payouts {
				if po.Status != accruals.PayoutStatusPending || po.NotifiedAt != "" || po.ExpectedDate == "" {
					continue
				}
				// Notify starting the day AFTER expected_date.
				if today <= po.ExpectedDate {
					continue
				}
				kindLabel := "Аванс"
				if po.Kind == accruals.PayoutKindFinal {
					kindLabel = "Основная зарплата (за вычетом аванса)"
				}
				msg := fmt.Sprintf(
					"💳 %s за %s (%s)\nОжидалось: %.2f %s\nДеньги пришли?",
					kindLabel, po.YearMonth, po.ProfileName, po.PlannedAmount, po.Currency,
				)
				kb := &InlineKeyboardMarkup{
					InlineKeyboard: [][]InlineKeyboardButton{
						{
							{Text: fmt.Sprintf("✅ Подтвердить %.2f", po.PlannedAmount), CallbackData: fmt.Sprintf("payok:%d:%s:%s", po.ProfileID, po.YearMonth, po.Kind)},
							{Text: "✏️ Другая сумма", CallbackData: fmt.Sprintf("payedit:%d:%s:%s", po.ProfileID, po.YearMonth, po.Kind)},
						},
					},
				}
				if err := targetAPI.SendMessage(ctx, targetChat, msg, kb); err != nil {
					continue
				}
				_, _ = b.db.ExecContext(ctx, `
					INSERT INTO salary_payouts (user_id, profile_id, year_month, kind, planned_cents, status, notified_at)
					VALUES (?, ?, ?, ?, ?, 'pending', ?)
					ON CONFLICT(profile_id, year_month, kind) DO UPDATE SET
						notified_at = CASE WHEN salary_payouts.notified_at = '' THEN excluded.notified_at ELSE salary_payouts.notified_at END,
						updated_at = strftime('%Y-%m-%dT%H:%M:%SZ', 'now')
				`, c.userID, po.ProfileID, po.YearMonth, po.Kind, po.PlannedCents, now.UTC().Format("2006-01-02T15:04:05Z"))
				sent++
			}
		}
	}
	return sent, nil
}

func (b *Bot) handlePayoutCallback(ctx context.Context, api API, cb *CallbackQuery, userID int64, data string) error {
	tgUserID := cb.From.ID
	chatID := cb.Message.Chat.ID
	parts := strings.Split(data, ":")
	if len(parts) != 4 {
		_ = api.AnswerCallbackQuery(ctx, cb.ID, "Ошибка формата")
		return nil
	}
	pid, err := strconv.ParseInt(parts[1], 10, 64)
	if err != nil || pid <= 0 {
		_ = api.AnswerCallbackQuery(ctx, cb.ID, "Ошибка профиля")
		return nil
	}
	ym := parts[2]
	kind := parts[3]

	if parts[0] == "payok" {
		var po accruals.SalaryPayout
		err := b.backend.CallAsUser(ctx, userID, "POST", "/api/accruals/payouts/confirm", accruals.ConfirmPayoutInput{
			ProfileID: pid,
			YearMonth: ym,
			Kind:      kind,
		}, &po)
		if err != nil {
			_ = api.AnswerCallbackQuery(ctx, cb.ID, "Не удалось подтвердить")
			return nil
		}
		_ = api.AnswerCallbackQuery(ctx, cb.ID, "Подтверждено!")
		kindLabel := "Аванс"
		if kind == accruals.PayoutKindFinal {
			kindLabel = "Основная зарплата"
		}
		return api.SendMessage(ctx, chatID, fmt.Sprintf("✅ %s за %s (%s) подтверждён: %.2f %s", kindLabel, ym, po.ProfileName, po.ActualAmount, po.Currency), nil)
	}

	if parts[0] == "payedit" {
		b.setState(tgUserID, userFlowState{
			Mode:       "payout_amount",
			ProfileID:  pid,
			PayoutYM:   ym,
			PayoutKind: kind,
		})
		_ = api.AnswerCallbackQuery(ctx, cb.ID, "Введите сумму")
		return api.SendMessage(ctx, chatID, "Отправьте фактическую сумму и (при желании) причину разницы, например:\n`450 удержали за ...`", &InlineKeyboardMarkup{
			InlineKeyboard: [][]InlineKeyboardButton{{{Text: "❌ Отмена", CallbackData: "cancel_action"}}},
		})
	}
	return nil
}

func (b *Bot) commitPayoutAmount(ctx context.Context, api API, tgUserID, chatID, userID int64, st userFlowState, text string) error {
	fields := strings.Fields(strings.TrimSpace(text))
	if len(fields) == 0 {
		return api.SendMessage(ctx, chatID, "Введите сумму числом, например: 450 причина", nil)
	}
	numStr := strings.ReplaceAll(fields[0], ",", ".")
	val, err := strconv.ParseFloat(numStr, 64)
	if err != nil || val < 0 {
		return api.SendMessage(ctx, chatID, "Не удалось распознать сумму. Пример: 450.50 удержали за ...", nil)
	}
	note := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(text), fields[0]))

	var po accruals.SalaryPayout
	err = b.backend.CallAsUser(ctx, userID, "POST", "/api/accruals/payouts/confirm", accruals.ConfirmPayoutInput{
		ProfileID:    st.ProfileID,
		YearMonth:    st.PayoutYM,
		Kind:         st.PayoutKind,
		ActualAmount: &val,
		Note:         note,
	}, &po)
	b.clearState(tgUserID)
	if err != nil {
		return api.SendMessage(ctx, chatID, "Ошибка сохранения выплаты: "+err.Error(), mainReplyKeyboard())
	}

	kindLabel := "Аванс"
	if st.PayoutKind == accruals.PayoutKindFinal {
		kindLabel = "Основная зарплата"
	}
	diffStr := ""
	if po.DiffCents != 0 {
		sign := "+"
		if po.DiffCents < 0 {
			sign = ""
		}
		diffStr = fmt.Sprintf(" (разница: %s%.2f %s)", sign, po.DiffAmount, po.Currency)
	}
	noteStr := ""
	if po.Note != "" {
		noteStr = "\nКомментарий: " + po.Note
	}
	return api.SendMessage(ctx, chatID, fmt.Sprintf("✅ %s за %s (%s): %.2f %s%s%s", kindLabel, po.YearMonth, po.ProfileName, po.ActualAmount, po.Currency, diffStr, noteStr), mainReplyKeyboard())
}
