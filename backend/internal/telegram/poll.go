package telegram

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/avpdev/obol/internal/profiles"
)

// Attendance poll: when enabled in a salary profile's settings, the runner
// checks every minute and, at the configured weekday/time (weekly) or on the
// last day of the month (monthly), sends one deduplicated card per period.
// Buttons in the card write day statuses through the HTTP API.

type pollCandidate struct {
	userID     int64
	profileID  int64
	profileNm  string
	chatID     int64
	chatThread int64
	dmEnabled  int
	mode       string
	weekday    int
	timeOfDay  string
}

func isoWeekdayOf(t time.Time) int {
	d := int(t.Weekday())
	if d == 0 {
		return 7
	}
	return d
}

func weekPeriod(now time.Time) (time.Time, time.Time) {
	day := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	start := day.AddDate(0, 0, -(isoWeekdayOf(day) - 1))
	return start, start.AddDate(0, 0, 6)
}

func monthPeriod(now time.Time) (time.Time, time.Time) {
	start := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, now.Location())
	return start, start.AddDate(0, 1, -1)
}

// CheckAndNotifyAttendancePolls sends due attendance polls. Called every
// minute by the runner; deduplication lives in telegram_poll_alerts.
func (b *Bot) CheckAndNotifyAttendancePolls(ctx context.Context, api API, now time.Time) (int, error) {
	notifyChatStr, _ := b.settings.GetAppSetting(ctx, "telegram_notify_chat_id", "")
	notifyThreadStr, _ := b.settings.GetAppSetting(ctx, "telegram_notify_thread_id", "")
	linkThreadStr, _ := b.settings.GetAppSetting(ctx, "telegram_link_thread_id", "")
	groupChatID, _ := strconv.ParseInt(strings.TrimSpace(notifyChatStr), 10, 64)
	groupThreadID, _ := strconv.ParseInt(strings.TrimSpace(notifyThreadStr), 10, 64)
	linkThreadID, _ := strconv.ParseInt(strings.TrimSpace(linkThreadStr), 10, 64)

	rows, err := b.db.QueryContext(ctx, `
		SELECT wp.user_id, wp.id, wp.name,
		       COALESCE(tl.telegram_chat_id, 0), COALESCE(tl.notifications_enabled, 1),
		       COALESCE(json_extract(ps.payment_rules_json, '$.telegram_poll_mode'), 'weekly'),
		       COALESCE(json_extract(ps.payment_rules_json, '$.telegram_poll_weekday'), 5),
		       COALESCE(json_extract(ps.payment_rules_json, '$.telegram_poll_time'), '19:00')
		FROM work_profiles wp
		LEFT JOIN telegram_links tl ON tl.user_id = wp.user_id
		LEFT JOIN profile_settings ps ON ps.profile_id = wp.id
		WHERE wp.is_archived = 0
		  AND COALESCE(json_extract(ps.payment_rules_json, '$.telegram_poll_enabled'), 0) = 1
	`)
	if err != nil {
		return 0, err
	}
	defer rows.Close()
	var cands []pollCandidate
	for rows.Next() {
		var c pollCandidate
		if err := rows.Scan(&c.userID, &c.profileID, &c.profileNm, &c.chatID, &c.dmEnabled, &c.mode, &c.weekday, &c.timeOfDay); err != nil {
			return 0, err
		}
		cands = append(cands, c)
	}
	if err := rows.Err(); err != nil {
		return 0, err
	}

	sent := 0
	nowHM := now.Format("15:04")
	for _, c := range cands {
		var start, end time.Time
		var periodKey string
		if c.mode == "monthly" {
			if now.AddDate(0, 0, 1).Month() != now.Month() {
				// last day of month
			} else {
				continue
			}
			start, end = monthPeriod(now)
			periodKey = "M:" + start.Format("2006-01")
		} else {
			if isoWeekdayOf(now) != c.weekday {
				continue
			}
			start, end = weekPeriod(now)
			periodKey = "W:" + start.Format("2006-01-02") + ":" + end.Format("2006-01-02")
		}
		if nowHM < c.timeOfDay {
			continue
		}

		type target struct{ chatID, threadID int64 }
		var targets []target
		if c.chatID != 0 && c.dmEnabled != 0 {
			thread := int64(0)
			if c.chatID < 0 && linkThreadID > 0 {
				thread = linkThreadID
			}
			if !(groupChatID == c.chatID && groupThreadID > 0 && thread == 0) {
				targets = append(targets, target{c.chatID, thread})
			}
		}
		if groupChatID != 0 {
			dup := false
			for _, t := range targets {
				if t.chatID == groupChatID && t.threadID == groupThreadID {
					dup = true
				}
			}
			if !dup {
				targets = append(targets, target{groupChatID, groupThreadID})
			}
		}
		if len(targets) == 0 {
			continue
		}

		res, err := b.db.ExecContext(ctx, `
			INSERT OR IGNORE INTO telegram_poll_alerts (profile_id, period_key, sent_date)
			VALUES (?, ?, ?)
		`, c.profileID, periodKey, now.Format("2006-01-02"))
		if err != nil {
			continue
		}
		if n, _ := res.RowsAffected(); n == 0 {
			continue
		}

		text, kb := b.attendancePollCard(ctx, c.userID, c.profileID, c.profileNm, start, end)
		delivered := false
		for _, t := range targets {
			if err := api.SendMessageInTopic(ctx, t.chatID, t.threadID, text, kb); err == nil {
				delivered = true
			}
		}
		if delivered {
			sent++
		} else {
			_, _ = b.db.ExecContext(ctx, `DELETE FROM telegram_poll_alerts WHERE profile_id = ? AND period_key = ? AND sent_date = ?`,
				c.profileID, periodKey, now.Format("2006-01-02"))
		}
	}
	return sent, nil
}

func (b *Bot) attendancePollCard(ctx context.Context, userID, profileID int64, profileName string, start, end time.Time) (string, *InlineKeyboardMarkup) {
	suffix := fmt.Sprintf("%d:%s:%s", profileID, start.Format("2006-01-02"), end.Format("2006-01-02"))
	mk := func(text, prefix string) InlineKeyboardButton {
		return InlineKeyboardButton{Text: text, CallbackData: prefix + suffix}
	}
	kb := &InlineKeyboardMarkup{InlineKeyboard: [][]InlineKeyboardButton{
		{mk("✅ Всё по графику", "attok:")},
		{mk("🤒 Больничный", "att:sick:"), mk("🏖 Отпуск", "att:vacation:")},
		{mk("🎓 Учёба", "att:study:"), mk("⏸ За свой счёт", "att:unpaid:")},
		{mk("➕ Доп. смена", "att:extra:")},
	}}
	text := fmt.Sprintf("🗓 Опрос по окладу (%s)\nПериод: %s — %s\n\nВсё по графику или были отклонения?",
		profileName, start.Format("02.01.2006"), end.Format("02.01.2006"))
	return text, kb
}

// sendAttendancePollManually sends the current week poll on demand (/attendance).
func (b *Bot) sendAttendancePollManually(ctx context.Context, api API, chatID, userID int64, activeProfileID *int64) error {
	var profs []profiles.Profile
	if err := b.backend.CallAsUser(ctx, userID, "GET", "/api/profiles", nil, &profs); err != nil {
		return err
	}
	var target *profiles.Profile
	for i := range profs {
		if activeProfileID != nil && profs[i].ID == *activeProfileID {
			target = &profs[i]
			break
		}
	}
	if target == nil {
		for i := range profs {
			if profs[i].Settings.PaymentRules.TelegramPollEnabled || profs[i].Settings.PaymentRules.HasFixedSalary {
				target = &profs[i]
				break
			}
		}
	}
	if target == nil && len(profs) > 0 {
		target = &profs[0]
	}
	if target == nil {
		return api.SendMessage(ctx, chatID, "Нет профилей для опроса. Создайте профиль в веб-приложении Obol.", mainReplyKeyboard())
	}
	start, end := weekPeriod(time.Now())
	text, kb := b.attendancePollCard(ctx, userID, target.ID, target.Name, start, end)
	return api.SendMessage(ctx, chatID, text, kb)
}

type attendanceCalendarResp struct {
	PaidDays        float64 `json:"paid_days"`
	NormDays        float64 `json:"norm_days"`
	EffectiveAmount float64 `json:"effective_amount"`
	Currency        string  `json:"currency"`
}

func (b *Bot) handleAttendanceCallback(ctx context.Context, api API, cb *CallbackQuery, userID int64, data string) error {
	chatID := cb.Message.Chat.ID
	parts := strings.Split(data, ":")
	// attok:<pid>:<from>:<to> | att:<status>:<pid>:<from>:<to>
	var status string
	var pid int64
	var from, to string
	if parts[0] == "attok" && len(parts) == 4 {
		status, from, to = "", parts[2], parts[3]
		pid, _ = strconv.ParseInt(parts[1], 10, 64)
	} else if parts[0] == "att" && len(parts) == 5 {
		status, from, to = parts[1], parts[3], parts[4]
		pid, _ = strconv.ParseInt(parts[2], 10, 64)
	} else {
		_ = api.AnswerCallbackQuery(ctx, cb.ID, "Ошибка формата")
		return nil
	}
	if pid <= 0 {
		_ = api.AnswerCallbackQuery(ctx, cb.ID, "Ошибка профиля")
		return nil
	}

	applyFrom, applyTo := from, to
	if status == "extra" {
		// One extra shift: first non-working weekday in the period.
		date, ok := b.firstOffDay(ctx, userID, pid, from, to)
		if !ok {
			_ = api.AnswerCallbackQuery(ctx, cb.ID, "Нет выходного дня в периоде")
			return nil
		}
		applyFrom, applyTo = date, date
	}
	body := map[string]any{"profile_id": pid, "from_date": applyFrom, "to_date": applyTo, "status": status}
	if err := b.backend.CallAsUser(ctx, userID, "PUT", "/api/accruals/calendar/day", body, nil); err != nil {
		_ = api.AnswerCallbackQuery(ctx, cb.ID, "Не удалось сохранить")
		return api.SendMessage(ctx, chatID, "Ошибка сохранения опроса: "+err.Error(), nil)
	}
	_ = api.AnswerCallbackQuery(ctx, cb.ID, "Сохранено")

	var cal attendanceCalendarResp
	month := from[:7]
	_ = b.backend.CallAsUser(ctx, userID, "GET", fmt.Sprintf("/api/accruals/calendar?month=%s&profile_id=%d", month, pid), nil, &cal)
	label := map[string]string{"": "всё по графику", "sick": "больничный", "vacation": "отпуск", "study": "учёба", "unpaid": "за свой счёт", "extra": "доп. смена"}[status]
	msg := fmt.Sprintf("✅ Опрос закрыт: %s (%s — %s).", label, from, to)
	if cal.NormDays > 0 {
		msg += fmt.Sprintf("\nОплачено дней: %.0f из %.0f за месяц.", cal.PaidDays, cal.NormDays)
	}
	return api.SendMessage(ctx, chatID, msg, mainReplyKeyboard())
}

func (b *Bot) firstOffDay(ctx context.Context, userID, pid int64, from, to string) (string, bool) {
	var prof profiles.Profile
	if err := b.backend.CallAsUser(ctx, userID, "GET", fmt.Sprintf("/api/profiles/%d", pid), nil, &prof); err != nil {
		return "", false
	}
	mask := prof.Settings.PaymentRules.WorkdaysMask
	if len(mask) != 7 {
		mask = "1111100"
	}
	start, err1 := time.Parse("2006-01-02", from)
	end, err2 := time.Parse("2006-01-02", to)
	if err1 != nil || err2 != nil {
		return "", false
	}
	for d := start; !d.After(end); d = d.AddDate(0, 0, 1) {
		if mask[isoWeekdayOf(d)-1] == '0' {
			return d.Format("2006-01-02"), true
		}
	}
	return "", false
}
