package telegram

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"
)

type workRemindCandidate struct {
	userID      int64
	profileID   int64
	profileName string
	currency    string
	startDate   string
	workdays    string
	remindTime  string
	chatID      int64
	dmEnabled   int
}

// CheckAndNotifyDailyWorkReminder sends an evening reminder if a work-tracking
// profile has no work_entries logged for today yet. Deduplicated per day via
// telegram_poll_alerts (period_key = "work_remind:YYYY-MM-DD").
func (b *Bot) CheckAndNotifyDailyWorkReminder(ctx context.Context, api API, now time.Time) (int, error) {
	groupChatID, groupThreadID := b.resolveNotifyTopic(ctx)
	linkThreadStr, _ := b.settings.GetAppSetting(ctx, "telegram_link_thread_id", "")
	linkThreadID, _ := strconv.ParseInt(strings.TrimSpace(linkThreadStr), 10, 64)

	rows, err := b.db.QueryContext(ctx, `
		SELECT wp.user_id, wp.id, wp.name,
		       COALESCE(json_extract(ps.payment_rules_json, '$.currency'), 'BYN'),
		       COALESCE(json_extract(ps.payment_rules_json, '$.salary_start_date'), ''),
		       COALESCE(json_extract(ps.payment_rules_json, '$.workdays_mask'), ''),
		       COALESCE(json_extract(ps.payment_rules_json, '$.work_remind_time'), '19:00'),
		       COALESCE(tl.telegram_chat_id, 0),
		       COALESCE(tl.notifications_enabled, 1)
		FROM work_profiles wp
		JOIN profile_settings ps ON ps.profile_id = wp.id
		LEFT JOIN telegram_links tl ON tl.user_id = wp.user_id
		WHERE wp.is_archived = 0
		  AND COALESCE(json_extract(ps.payment_rules_json, '$.work_remind_enabled'), 0) = 1
		  AND (
		      COALESCE(json_extract(ps.enabled_sections_json, '$.timesheet'), 0) = 1
		      OR COALESCE(json_extract(ps.accounting_model_json, '$.track_works'), 0) = 1
		  )
	`)
	if err != nil {
		return 0, err
	}
	defer rows.Close()

	var cands []workRemindCandidate
	for rows.Next() {
		var c workRemindCandidate
		if err := rows.Scan(&c.userID, &c.profileID, &c.profileName, &c.currency, &c.startDate, &c.workdays, &c.remindTime, &c.chatID, &c.dmEnabled); err != nil {
			return 0, err
		}
		cands = append(cands, c)
	}
	if err := rows.Err(); err != nil {
		return 0, err
	}

	today := now.Format("2006-01-02")
	todayRU := now.Format("02.01.2006")
	hhmm := now.Format("15:04")
	periodKey := "work_remind:" + today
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

		if c.startDate != "" && today < c.startDate {
			continue
		}
		// Only remind on scheduled working days (no schedule or day off -> skip).
		wdIdx := isoWeekdayOf(now) - 1
		if len(c.workdays) < 7 || wdIdx < 0 || wdIdx >= 7 || c.workdays[wdIdx] != '1' {
			continue
		}
		// Skip if today is marked in attendance as non-working (day_off, vacation, sick, unpaid).
		var attStatus string
		_ = b.db.QueryRowContext(ctx, `SELECT COALESCE(status, '') FROM profile_day_statuses WHERE profile_id = ? AND work_date = ?`, c.profileID, today).Scan(&attStatus)
		if attStatus == "day_off" || attStatus == "vacation" || attStatus == "sick" || attStatus == "unpaid" {
			continue
		}
		remindAt := strings.TrimSpace(c.remindTime)
		if len(remindAt) != 5 {
			remindAt = "19:00"
		}
		if hhmm < remindAt {
			continue
		}

		// Skip if any work entry is already logged today for this profile.
		var count int
		if err := b.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM work_entries WHERE profile_id = ? AND work_date = ?`, c.profileID, today).Scan(&count); err != nil || count > 0 {
			continue
		}

		res, err := b.db.ExecContext(ctx, `
			INSERT OR IGNORE INTO telegram_poll_alerts (profile_id, period_key, sent_date)
			VALUES (?, ?, ?)
		`, c.profileID, periodKey, today)
		if err != nil {
			continue
		}
		affected, _ := res.RowsAffected()
		if affected == 0 {
			continue
		}

		msg := fmt.Sprintf("📝 Напоминание (%s)\nЗа сегодня (%s) ещё нет записей о работе.", c.profileName, todayRU)
		kb := &InlineKeyboardMarkup{
			InlineKeyboard: [][]InlineKeyboardButton{
				{
					{Text: "✍️ Записать работу", CallbackData: fmt.Sprintf("worklog_start:%d", c.profileID)},
					{Text: "⏭ Пропустить сегодня", CallbackData: fmt.Sprintf("worklog_skip:%d:%s", c.profileID, today)},
				},
			},
		}
		if err := targetAPI.SendMessage(ctx, targetChat, msg, kb); err != nil {
			_, _ = b.db.ExecContext(ctx, `DELETE FROM telegram_poll_alerts WHERE profile_id = ? AND period_key = ? AND sent_date = ?`, c.profileID, periodKey, today)
			continue
		}
		sent++
	}
	return sent, nil
}

func (b *Bot) handleWorkReminderCallback(ctx context.Context, api API, cb *CallbackQuery, userID int64, data string) error {
	ownsProfile := func(pid int64) bool {
		if pid <= 0 {
			return false
		}
		var one int
		return b.db.QueryRowContext(ctx, `SELECT 1 FROM work_profiles WHERE id = ? AND user_id = ?`, pid, userID).Scan(&one) == nil
	}

	if strings.HasPrefix(data, "worklog_skip:") {
		parts := strings.Split(strings.TrimPrefix(data, "worklog_skip:"), ":")
		if len(parts) != 2 {
			_ = api.AnswerCallbackQuery(ctx, cb.ID, "Ошибка формата")
			return nil
		}
		pid, err := strconv.ParseInt(parts[0], 10, 64)
		if err != nil || !ownsProfile(pid) {
			_ = api.AnswerCallbackQuery(ctx, cb.ID, "Профиль не найден")
			return nil
		}
		dateStr := parts[1]
		_, _ = b.db.ExecContext(ctx, `
			INSERT OR IGNORE INTO telegram_poll_alerts (profile_id, period_key, sent_date)
			VALUES (?, ?, ?)
		`, pid, "work_remind:"+dateStr, dateStr)
		_ = api.AnswerCallbackQuery(ctx, cb.ID, "Пропущено")
		return api.SendMessage(ctx, cb.Message.Chat.ID, "⏭ Пропущено на сегодня.", mainReplyKeyboard())
	}

	if strings.HasPrefix(data, "worklog_start:") {
		pid, err := strconv.ParseInt(strings.TrimPrefix(data, "worklog_start:"), 10, 64)
		if err != nil || !ownsProfile(pid) {
			_ = api.AnswerCallbackQuery(ctx, cb.ID, "Некорректный профиль")
			return nil
		}
		b.mu.Lock()
		b.states[cb.From.ID] = userFlowState{
			Mode:      "free_work_text",
			ProfileID: pid,
		}
		b.mu.Unlock()
		_ = api.AnswerCallbackQuery(ctx, cb.ID, "Введите описание")
		return api.SendMessage(
			ctx,
			cb.Message.Chat.ID,
			"✍️ Напишите, что сделали сегодня (можно без суммы, например: «Настройка оборудования» или «Монтаж, 150»):",
			nil,
		)
	}
	return nil
}

func (b *Bot) commitFreeWorkText(ctx context.Context, api API, tgUserID, chatID, userID int64, st userFlowState, text string) error {
	raw := strings.TrimSpace(text)
	if raw == "" {
		return api.SendMessage(ctx, chatID, "Описание не может быть пустым. Напишите, что сделали:", nil)
	}

	name := raw
	price := 0.0
	if idx := strings.LastIndex(raw, ","); idx > 0 {
		tail := strings.TrimSpace(raw[idx+1:])
		tailClean := strings.ReplaceAll(strings.ReplaceAll(tail, ",", "."), " ", "")
		if v, err := strconv.ParseFloat(tailClean, 64); err == nil && v >= 0 {
			name = strings.TrimSpace(raw[:idx])
			price = v
		}
	}
	if name == "" {
		name = raw
	}

	workDate := time.Now().Format("2006-01-02")

	payload := map[string]any{
		"profile_id":      st.ProfileID,
		"work_date":       workDate,
		"custom_name":     name,
		"quantity":        1,
		"unit":            "шт",
		"unit_price":      price,
		"save_to_catalog": false,
	}
	var created map[string]any
	if err := b.backend.CallAsUser(ctx, userID, "POST", "/api/work-entries", payload, &created); err != nil {
		return api.SendMessage(ctx, chatID, fmt.Sprintf("Ошибка сохранения: %v", err), mainReplyKeyboard())
	}

	b.clearState(tgUserID)
	if price > 0 {
		return api.SendMessage(ctx, chatID, fmt.Sprintf("✅ Записано за %s: %s (%.2f)", workDate, name, price), mainReplyKeyboard())
	}
	return api.SendMessage(ctx, chatID, fmt.Sprintf("✅ Записано за %s: %s (без суммы)", workDate, name), mainReplyKeyboard())
}
