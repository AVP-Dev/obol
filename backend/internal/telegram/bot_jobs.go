package telegram

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/avpdev/obol/internal/buildinfo"
	"github.com/avpdev/obol/internal/orders"
	"github.com/avpdev/obol/internal/settings"
)

func (b *Bot) CheckAndNotifyDeadlines(ctx context.Context, api API, now time.Time) (int, error) {
	notifyDaysStr, _ := b.settings.GetAppSetting(ctx, settings.KeyDeadlineNotifyDays, "1")
	notifyDays, err := strconv.Atoi(strings.TrimSpace(notifyDaysStr))
	if err != nil || notifyDays < 0 {
		notifyDays = 1
	}

	today := now.Format("2006-01-02")
	soonCutoff := now.AddDate(0, 0, notifyDays).Format("2006-01-02")

	notifyChatStr, _ := b.settings.GetAppSetting(ctx, settings.KeyTelegramNotifyChatID, "")
	notifyThreadStr, _ := b.settings.GetAppSetting(ctx, settings.KeyTelegramNotifyThreadID, "")
	linkThreadStr, _ := b.settings.GetAppSetting(ctx, settings.KeyTelegramLinkThreadID, "")
	groupChatID, _ := strconv.ParseInt(strings.TrimSpace(notifyChatStr), 10, 64)
	groupThreadID, _ := strconv.ParseInt(strings.TrimSpace(notifyThreadStr), 10, 64)
	linkThreadID, _ := strconv.ParseInt(strings.TrimSpace(linkThreadStr), 10, 64)

	rows, err := b.db.QueryContext(ctx, `
		SELECT o.id, o.title, COALESCE(o.deadline, ''), wp.name, o.status,
		       COALESCE(tl.telegram_chat_id, 0), COALESCE(tl.notifications_enabled, 1)
		FROM orders o
		JOIN work_profiles wp ON wp.id = o.profile_id
		LEFT JOIN telegram_links tl ON tl.user_id = wp.user_id
		WHERE o.status IN ('new', 'in_progress', 'pending')
	`)
	if err != nil {
		return 0, err
	}
	defer rows.Close()

	type alertItem struct {
		orderID   int64
		title     string
		deadline  string
		profName  string
		status    string
		dmChatID  int64
		dmEnabled int
		kind      string
	}
	var items []alertItem
	for rows.Next() {
		var it alertItem
		if err := rows.Scan(&it.orderID, &it.title, &it.deadline, &it.profName, &it.status, &it.dmChatID, &it.dmEnabled); err != nil {
			return 0, err
		}
		if it.deadline != "" && it.deadline < today {
			it.kind = "overdue"
			items = append(items, it)
		} else if it.deadline != "" && it.deadline <= soonCutoff {
			it.kind = "upcoming"
			items = append(items, it)
		} else if it.status == orders.StatusInProgress {
			it.kind = "unfinished"
			items = append(items, it)
		}
	}
	if err := rows.Err(); err != nil {
		return 0, err
	}

	type notifyTarget struct {
		chatID   int64
		threadID int64
	}
	sentCount := 0
	for _, it := range items {
		var targets []notifyTarget
		if it.dmChatID != 0 && it.dmEnabled != 0 {
			dmThread := int64(0)
			if it.dmChatID < 0 && linkThreadID > 0 {
				dmThread = linkThreadID
			}
			// Never send a second General message when DM chat ID equals configured group+topic.
			if !(groupChatID == it.dmChatID && groupThreadID > 0 && dmThread == 0) {
				targets = append(targets, notifyTarget{chatID: it.dmChatID, threadID: dmThread})
			}
		}
		if groupChatID != 0 {
			dup := false
			for _, t := range targets {
				if t.chatID == groupChatID && t.threadID == groupThreadID {
					dup = true
					break
				}
			}
			if !dup {
				targets = append(targets, notifyTarget{chatID: groupChatID, threadID: groupThreadID})
			}
		}
		if len(targets) == 0 {
			continue
		}

		res, err := b.db.ExecContext(ctx, `
			INSERT OR IGNORE INTO telegram_deadline_alerts (order_id, alert_kind, alert_date)
			VALUES (?, ?, ?)
		`, it.orderID, it.kind, today)
		if err != nil {
			continue
		}
		affected, _ := res.RowsAffected()
		if affected == 0 {
			continue
		}

		var text string
		switch it.kind {
		case "overdue":
			text = fmt.Sprintf("⚠ Просрочен дедлайн (%s)\nЗаказ #%d: %s\nСрок: %s", it.profName, it.orderID, it.title, it.deadline)
		case "upcoming":
			text = fmt.Sprintf("⏰ Скоро дедлайн (%s)\nЗаказ #%d: %s\nСрок: %s", it.profName, it.orderID, it.title, it.deadline)
		default:
			text = fmt.Sprintf("📌 Незавершённый заказ (%s)\nЗаказ #%d: %s (в работе)", it.profName, it.orderID, it.title)
		}
		delivered := false
		for _, target := range targets {
			if err := api.SendMessageInTopic(ctx, target.chatID, target.threadID, text, nil); err == nil {
				delivered = true
			}
		}
		if delivered {
			sentCount++
		} else {
			_, _ = b.db.ExecContext(ctx, `DELETE FROM telegram_deadline_alerts WHERE order_id = ? AND alert_kind = ? AND alert_date = ?`, it.orderID, it.kind, today)
		}
	}
	return sentCount, nil
}

func (b *Bot) SendScheduledOrManualBackup(ctx context.Context, api API, chatID, threadID int64, slots int, force bool, now time.Time) (settings.TelegramBackupState, error) {
	_, days, backupTime, cfgSlots, state := b.settings.GetTelegramBackupConfig(ctx)
	if slots <= 0 {
		slots = cfgSlots
	}
	if len(state.MessageIDs) != slots {
		rawState, _ := b.settings.GetAppSetting(ctx, settings.KeyTelegramBackupState, "")
		state = settings.ParseBackupState(rawState, slots)
	}

	today := now.Format("2006-01-02")
	if !force {
		if chatID == 0 {
			return state, nil
		}
		isoDay := int(now.Weekday())
		if isoDay == 0 {
			isoDay = 7
		}
		dayMatch := false
		for _, d := range days {
			if d == isoDay {
				dayMatch = true
				break
			}
		}
		if !dayMatch || now.Format("15:04") < backupTime || state.LastSentDate >= today {
			return state, nil
		}
	}

	backupPath, err := b.settings.CreateBackupFile(ctx)
	if err != nil {
		state.LastError = err.Error()
		_ = b.settings.SaveTelegramBackupState(ctx, state)
		return state, err
	}
	defer func() { _ = os.Remove(backupPath) }()

	if err := settings.SanitizeBackupFile(ctx, backupPath); err != nil {
		state.LastError = err.Error()
		_ = b.settings.SaveTelegramBackupState(ctx, state)
		return state, err
	}

	data, err := os.ReadFile(backupPath)
	if err != nil {
		state.LastError = err.Error()
		_ = b.settings.SaveTelegramBackupState(ctx, state)
		return state, err
	}

	slot := state.NextSlot % slots
	filename := fmt.Sprintf("obol-backup-%s.sqlite", now.Format("20060102-1504"))
	caption := fmt.Sprintf(
		"🗄 Резервная копия Obol (Слот %d/%d)\nДата: %s\nРазмер: %.1f КБ",
		slot+1, slots, now.Format("02.01.2006 15:04"), float64(len(data))/1024.0,
	)

	var msgID int64
	if state.MessageIDs[slot] > 0 {
		editedID, editErr := api.EditMessageMediaDocument(ctx, chatID, state.MessageIDs[slot], filename, data, caption)
		if editErr == nil {
			msgID = editedID
		} else {
			msgID, err = api.SendDocumentInTopic(ctx, chatID, threadID, filename, data, caption)
		}
	} else {
		msgID, err = api.SendDocumentInTopic(ctx, chatID, threadID, filename, data, caption)
	}
	if err != nil {
		state.LastError = err.Error()
		_ = b.settings.SaveTelegramBackupState(ctx, state)
		return state, err
	}

	state.MessageIDs[slot] = msgID
	state.NextSlot = (slot + 1) % slots
	state.LastSentDate = today
	state.LastSentAt = now.UTC().Format(time.RFC3339)
	state.LastError = ""
	if err := b.settings.SaveTelegramBackupState(ctx, state); err != nil {
		return state, err
	}
	return state, nil
}

func (b *Bot) ResolveBackupTarget(ctx context.Context) (int64, int64) {
	chatStr, _ := b.settings.GetAppSetting(ctx, settings.KeyTelegramNotifyChatID, "")
	threadStr, _ := b.settings.GetAppSetting(ctx, settings.KeyTelegramNotifyThreadID, "")
	chatID, _ := strconv.ParseInt(strings.TrimSpace(chatStr), 10, 64)
	threadID, _ := strconv.ParseInt(strings.TrimSpace(threadStr), 10, 64)
	if chatID != 0 {
		return chatID, threadID
	}
	var linkedChat sql.NullInt64
	_ = b.db.QueryRowContext(ctx, `SELECT telegram_chat_id FROM telegram_links WHERE telegram_chat_id IS NOT NULL LIMIT 1`).Scan(&linkedChat)
	if linkedChat.Valid && linkedChat.Int64 != 0 {
		linkThreadStr, _ := b.settings.GetAppSetting(ctx, settings.KeyTelegramLinkThreadID, "")
		lt, _ := strconv.ParseInt(strings.TrimSpace(linkThreadStr), 10, 64)
		return linkedChat.Int64, lt
	}
	return 0, 0
}

func (b *Bot) CheckAndSendScheduledBackup(ctx context.Context, api API, now time.Time) (bool, error) {
	enabled, _, _, slots, prevState := b.settings.GetTelegramBackupConfig(ctx)
	if !enabled {
		return false, nil
	}
	chatID, threadID := b.ResolveBackupTarget(ctx)
	if chatID == 0 {
		return false, nil
	}
	today := now.Format("2006-01-02")
	wasSentToday := prevState.LastSentDate == today
	st, err := b.SendScheduledOrManualBackup(ctx, api, chatID, threadID, slots, false, now)
	if err != nil {
		return false, err
	}
	return !wasSentToday && st.LastSentDate == today, nil
}

// Runner manages the background Telegram polling loop and deadline check ticker.
type Runner struct {
	bot      *Bot
	settings *settings.Service

	mu     sync.Mutex
	cancel context.CancelFunc
	token  string
}

func NewRunner(bot *Bot, settingsSvc *settings.Service) *Runner {
	return &Runner{bot: bot, settings: settingsSvc}
}

func (r *Runner) ValidateToken(ctx context.Context, token string) (string, error) {
	vCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	me, err := NewHTTPClient(token).GetMe(vCtx)
	if err != nil {
		return "", err
	}
	return me.Username, nil
}

func (r *Runner) SendTestNotification(ctx context.Context, token string, chatID, threadID int64, text string) error {
	tCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	return NewHTTPClient(token).SendMessageInTopic(tCtx, chatID, threadID, text, mainReplyKeyboard())
}

func (r *Runner) SendBackupNow(ctx context.Context, token string, chatID, threadID int64, slots int) (settings.TelegramBackupState, error) {
	bCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	return r.bot.SendScheduledOrManualBackup(bCtx, NewHTTPClient(token), chatID, threadID, slots, true, time.Now())
}

func (r *Runner) StartOrReload(parentCtx context.Context, token string) {
	token = strings.TrimSpace(token)
	r.mu.Lock()
	if token == r.token && r.cancel != nil {
		r.mu.Unlock()
		return
	}
	if r.cancel != nil {
		r.cancel()
		r.cancel = nil
	}
	r.token = token
	if token == "" {
		r.mu.Unlock()
		return
	}
	ctx, cancel := context.WithCancel(parentCtx)
	r.cancel = cancel
	r.mu.Unlock()

	go r.loop(ctx, token)
}

func (r *Runner) loop(ctx context.Context, token string) {
	client := NewHTTPClient(token)
	if me, err := client.GetMe(ctx); err == nil && me.Username != "" {
		_ = r.settings.SetAppSetting(ctx, settings.KeyTelegramBotUsername, me.Username)
	} else if err != nil {
		log.Printf("telegram getMe failed: %v", err)
	}

	var offset int64
	deadlineTicker := time.NewTicker(15 * time.Minute)
	defer deadlineTicker.Stop()
	backupTicker := time.NewTicker(1 * time.Minute)
	defer backupTicker.Stop()

	_, _ = r.bot.CheckAndNotifyAppVersion(ctx, client, buildinfo.Current(), time.Now())
	_, _ = r.bot.CheckAndNotifyDeadlines(ctx, client, time.Now())
	_, _ = r.bot.CheckAndSendScheduledBackup(ctx, client, time.Now())
	_, _ = r.bot.CheckAndNotifyAttendancePolls(ctx, client, time.Now())
	_, _ = r.bot.CheckAndNotifyPayouts(ctx, client, time.Now())
	_, _ = r.bot.CheckAndNotifyDailyWorkReminder(ctx, client, time.Now())

	for {
		select {
		case <-ctx.Done():
			return
		case <-deadlineTicker.C:
			_, _ = r.bot.CheckAndNotifyDeadlines(ctx, client, time.Now())
		case <-backupTicker.C:
			if _, err := r.bot.CheckAndSendScheduledBackup(ctx, client, time.Now()); err != nil {
				log.Printf("telegram scheduled backup failed: %v", err)
			}
			_, _ = r.bot.CheckAndNotifyAttendancePolls(ctx, client, time.Now())
			_, _ = r.bot.CheckAndNotifyPayouts(ctx, client, time.Now())
			_, _ = r.bot.CheckAndNotifyDailyWorkReminder(ctx, client, time.Now())
		default:
		}

		updates, err := client.GetUpdates(ctx, offset, 25)
		if err != nil {
			if ctx.Err() != nil {
				return
			}
			select {
			case <-ctx.Done():
				return
			case <-time.After(3 * time.Second):
				continue
			}
		}
		for _, upd := range updates {
			if upd.UpdateID >= offset {
				offset = upd.UpdateID + 1
			}
			if err := r.bot.HandleUpdate(ctx, client, upd); err != nil {
				log.Printf("telegram handle update %d: %v", upd.UpdateID, err)
			}
		}
	}
}

type appUpdateNotifyState struct {
	Version   string `json:"version"`
	Commit    string `json:"commit"`
	ChatID    int64  `json:"chat_id"`
	ThreadID  int64  `json:"thread_id,omitempty"`
	MessageID int64  `json:"message_id"`
	UpdatedAt string `json:"updated_at"`
}

func formatVersionLabel(ver, commit string) string {
	ver = strings.TrimSpace(ver)
	commit = strings.TrimSpace(commit)
	if ver != "" && commit != "" {
		return fmt.Sprintf("%s (%s)", ver, commit)
	}
	if ver != "" {
		return ver
	}
	return commit
}

// CheckAndNotifyAppVersion sends or edits a single replaceable Telegram status message
// whenever Obol starts with a new build version/commit, using chat/topic configured in the UI.
func (b *Bot) CheckAndNotifyAppVersion(ctx context.Context, api API, info buildinfo.Info, now time.Time) (bool, error) {
	curVer := strings.TrimSpace(info.Version)
	curCommit := strings.TrimSpace(info.Commit)
	if (curVer == "" && curCommit == "") || (curVer == "dev" && curCommit == "local") {
		return false, nil
	}

	chatID, threadID := b.ResolveBackupTarget(ctx)
	if chatID == 0 {
		return false, nil
	}

	var prev appUpdateNotifyState
	if raw, err := b.settings.GetAppSetting(ctx, settings.KeyAppUpdateNotifyState, ""); err == nil && strings.TrimSpace(raw) != "" {
		_ = json.Unmarshal([]byte(raw), &prev)
	}

	if prev.Version == curVer && prev.Commit == curCommit && prev.ChatID == chatID && prev.ThreadID == threadID {
		return false, nil
	}

	curLabel := formatVersionLabel(curVer, curCommit)
	prevLabel := formatVersionLabel(prev.Version, prev.Commit)
	var text string
	if prevLabel != "" && (prev.Version != curVer || prev.Commit != curCommit) {
		text = fmt.Sprintf("✅ Obol обновлён\n%s → %s\nВремя: %s", prevLabel, curLabel, now.Format("02.01.2006 15:04 MST"))
	} else {
		text = fmt.Sprintf("✅ Obol запущен\nВерсия: %s\nВремя: %s", curLabel, now.Format("02.01.2006 15:04 MST"))
	}

	msgID := int64(0)
	if prev.MessageID > 0 && prev.ChatID == chatID && prev.ThreadID == threadID {
		err := api.EditMessageText(ctx, chatID, prev.MessageID, text)
		if err == nil || strings.Contains(strings.ToLower(err.Error()), "message is not modified") {
			msgID = prev.MessageID
		}
	}
	if msgID == 0 {
		var err error
		msgID, err = api.SendMessageInTopicWithID(ctx, chatID, threadID, text, nil)
		if err != nil {
			return false, err
		}
	}

	next := appUpdateNotifyState{
		Version:   curVer,
		Commit:    curCommit,
		ChatID:    chatID,
		ThreadID:  threadID,
		MessageID: msgID,
		UpdatedAt: now.UTC().Format(time.RFC3339),
	}
	if raw, err := json.Marshal(next); err == nil {
		if err := b.settings.SetAppSetting(ctx, settings.KeyAppUpdateNotifyState, string(raw)); err != nil {
			return true, err
		}
	}
	return true, nil
}
