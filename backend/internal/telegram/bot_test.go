package telegram_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/avpdev/obol/internal/accruals"
	"github.com/avpdev/obol/internal/analytics"
	"github.com/avpdev/obol/internal/auth"
	"github.com/avpdev/obol/internal/buildinfo"
	"github.com/avpdev/obol/internal/catalog"
	"github.com/avpdev/obol/internal/db"
	"github.com/avpdev/obol/internal/httpapi"
	"github.com/avpdev/obol/internal/orders"
	"github.com/avpdev/obol/internal/profiles"
	"github.com/avpdev/obol/internal/settings"
	"github.com/avpdev/obol/internal/telegram"
	"github.com/avpdev/obol/internal/timesheet"
)

type sentMessage struct {
	ChatID      int64
	ThreadID    int64
	Text        string
	ReplyMarkup any
}

type sentDoc struct {
	ChatID    int64
	ThreadID  int64
	MessageID int64
	Filename  string
	Caption   string
	Edited    bool
}

type mockTGAPI struct {
	mu   sync.Mutex
	sent []sentMessage
	edits []struct {
		ChatID    int64
		MessageID int64
		Text      string
	}
	failEdit  bool
	docs      []sentDoc
	nextMsgID int64
	callbacks []string
}

func (m *mockTGAPI) GetMe(_ context.Context) (*telegram.BotUser, error) {
	return &telegram.BotUser{ID: 1, Username: "obol_test_bot"}, nil
}

func (m *mockTGAPI) GetUpdates(_ context.Context, _ int64, _ int) ([]telegram.Update, error) {
	return nil, nil
}

func (m *mockTGAPI) SendMessage(_ context.Context, chatID int64, text string, rm any) error {
	return m.SendMessageInTopic(context.Background(), chatID, 0, text, rm)
}

func (m *mockTGAPI) SendMessageInTopic(_ context.Context, chatID, threadID int64, text string, rm any) error {
	_, err := m.SendMessageInTopicWithID(context.Background(), chatID, threadID, text, rm)
	return err
}

func (m *mockTGAPI) SendMessageInTopicWithID(_ context.Context, chatID, threadID int64, text string, rm any) (int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.nextMsgID++
	id := m.nextMsgID
	m.sent = append(m.sent, sentMessage{ChatID: chatID, ThreadID: threadID, Text: text, ReplyMarkup: rm})
	return id, nil
}

func (m *mockTGAPI) EditMessageText(_ context.Context, chatID, messageID int64, text string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.failEdit {
		return errors.New("telegram error editMessageText: Bad Request: message to edit not found")
	}
	m.edits = append(m.edits, struct {
		ChatID    int64
		MessageID int64
		Text      string
	}{ChatID: chatID, MessageID: messageID, Text: text})
	return nil
}

func (m *mockTGAPI) SendDocumentInTopic(_ context.Context, chatID, threadID int64, filename string, _ []byte, caption string) (int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.nextMsgID++
	id := m.nextMsgID
	m.docs = append(m.docs, sentDoc{ChatID: chatID, ThreadID: threadID, MessageID: id, Filename: filename, Caption: caption, Edited: false})
	return id, nil
}

func (m *mockTGAPI) EditMessageMediaDocument(_ context.Context, chatID, messageID int64, filename string, _ []byte, caption string) (int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.docs = append(m.docs, sentDoc{ChatID: chatID, MessageID: messageID, Filename: filename, Caption: caption, Edited: true})
	return messageID, nil
}

func (m *mockTGAPI) AnswerCallbackQuery(_ context.Context, cbID string, _ string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.callbacks = append(m.callbacks, cbID)
	return nil
}

func (m *mockTGAPI) lastMessage() sentMessage {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.sent[len(m.sent)-1]
}

func (m *mockTGAPI) sentMessages() []sentMessage {
	m.mu.Lock()
	defer m.mu.Unlock()
	cp := make([]sentMessage, len(m.sent))
	copy(cp, m.sent)
	return cp
}

func TestTelegramBotWorkflowNaturalTextAndAPIBridge(t *testing.T) {
	ctx := context.Background()
	dbPath := filepath.Join(t.TempDir(), "tg-test.sqlite")
	conn, err := db.Open(dbPath)
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer conn.Close()

	authSvc := auth.NewService(conn)
	profilesSvc := profiles.NewService(conn)
	catalogSvc := catalog.NewService(conn, profilesSvc)
	ordersSvc := orders.NewService(conn, profilesSvc)
	accrualsSvc := accruals.NewService(conn, profilesSvc)
	timesheetSvc := timesheet.NewService(conn, profilesSvc, accrualsSvc)
	analyticsSvc := analytics.NewService(conn, profilesSvc, accrualsSvc)
	settingsSvc := settings.NewService(conn, dbPath)

	srv := httpapi.NewServer(ctx, conn, authSvc, profilesSvc, catalogSvc, ordersSvc, timesheetSvc, accrualsSvc, analyticsSvc, settingsSvc, nil, nil)
	bot := telegram.NewBot(conn, srv, settingsSvc)

	u, _, _, err := authSvc.Setup(ctx, "tgowner", "secret123")
	if err != nil {
		t.Fatalf("setup user: %v", err)
	}
	p1, err := profilesSvc.Create(ctx, u.ID, profiles.UpsertInput{Name: "Монтаж"})
	if err != nil {
		t.Fatalf("create profile 1: %v", err)
	}
	p2, err := profilesSvc.Create(ctx, u.ID, profiles.UpsertInput{Name: "IT"})
	if err != nil {
		t.Fatalf("create profile 2: %v", err)
	}
	price := 45.0
	_, err = catalogSvc.Create(ctx, u.ID, catalog.UpsertInput{
		ProfileID: p1.ID, Name: "Замена аккумулятора", Unit: "шт", UnitPrice: &price,
	})
	if err != nil {
		t.Fatalf("create work type: %v", err)
	}
	dueToday := time.Now().Format("2006-01-02")
	ordDetail, err := ordersSvc.Create(ctx, u.ID, orders.CreateInput{
		ProfileID: p2.ID, Title: "Срочный API фикс", Deadline: &dueToday, Status: "new",
	})
	if err != nil {
		t.Fatalf("create order: %v", err)
	}

	linkInfo, err := settingsSvc.GenerateTelegramLinkCode(ctx, u.ID)
	if err != nil || linkInfo.LinkCode == "" {
		t.Fatalf("generate link code: %v", err)
	}

	api := &mockTGAPI{}
	tgUser := &telegram.TgUser{ID: 777001, Username: "worker_by"}

	// Unlinked user gets guidance.
	if err := bot.HandleUpdate(ctx, api, telegram.Update{
		Message: &telegram.Message{From: tgUser, Chat: telegram.Chat{ID: 555}, Text: "/stats"},
	}); err != nil {
		t.Fatalf("handle unlinked: %v", err)
	}
	if !strings.Contains(api.lastMessage().Text, "не привязан") {
		t.Fatalf("expected unlinked prompt, got %q", api.lastMessage().Text)
	}

	// Link account with /link CODE.
	if err := bot.HandleUpdate(ctx, api, telegram.Update{
		Message: &telegram.Message{From: tgUser, Chat: telegram.Chat{ID: 555}, Text: "/link " + linkInfo.LinkCode},
	}); err != nil {
		t.Fatalf("handle link: %v", err)
	}
	if !strings.Contains(api.lastMessage().Text, "успешно привязан") {
		t.Fatalf("expected linked message, got %q", api.lastMessage().Text)
	}

	// 1. Natural text quick logging: "Замена аккумуляторов, 5 штук, объект А" -> Confirmation -> Confirm callback.
	if err := bot.HandleUpdate(ctx, api, telegram.Update{
		Message: &telegram.Message{From: tgUser, Chat: telegram.Chat{ID: 555}, Text: "Замена аккумуляторов, 5 штук, объект А"},
	}); err != nil {
		t.Fatalf("handle natural text work: %v", err)
	}
	if !strings.Contains(api.lastMessage().Text, "Подтвердите запись") || !strings.Contains(api.lastMessage().Text, "225.00 Б̶") {
		t.Fatalf("expected confirmation card with 225.00 Б̶, got %q", api.lastMessage().Text)
	}
	if err := bot.HandleUpdate(ctx, api, telegram.Update{
		CallbackQuery: &telegram.CallbackQuery{
			ID: "cb_confirm", From: tgUser, Message: &telegram.Message{Chat: telegram.Chat{ID: 555}},
			Data: "confirm_work",
		},
	}); err != nil {
		t.Fatalf("handle confirm_work: %v", err)
	}
	if !strings.Contains(api.lastMessage().Text, "Сохранено в учёт работ") || !strings.Contains(api.lastMessage().Text, "225.00 Б̶") {
		t.Fatalf("expected saved confirmation, got %q", api.lastMessage().Text)
	}

	// 1b. Ad-hoc work entry (missing from catalog) -> enter price -> save + add to catalog.
	if err := bot.HandleUpdate(ctx, api, telegram.Update{
		Message: &telegram.Message{From: tgUser, Chat: telegram.Chat{ID: 555}, Text: "Настройка роутера, 2 шт, офис Б"},
	}); err != nil {
		t.Fatalf("handle adhoc work: %v", err)
	}
	if !strings.Contains(api.lastMessage().Text, "Укажите цену за 1 шт") {
		t.Fatalf("expected price prompt for ad-hoc work, got %q", api.lastMessage().Text)
	}
	if err := bot.HandleUpdate(ctx, api, telegram.Update{
		Message: &telegram.Message{From: tgUser, Chat: telegram.Chat{ID: 555}, Text: "75"},
	}); err != nil {
		t.Fatalf("handle custom price input: %v", err)
	}
	if !strings.Contains(api.lastMessage().Text, "Подтвердите запись в учёт работ") || !strings.Contains(api.lastMessage().Text, "150.00 Б̶") {
		t.Fatalf("expected confirmation card with 150.00 Б̶, got %q", api.lastMessage().Text)
	}
	if err := bot.HandleUpdate(ctx, api, telegram.Update{
		CallbackQuery: &telegram.CallbackQuery{
			ID: "cb_confirm_save", From: tgUser, Message: &telegram.Message{Chat: telegram.Chat{ID: 555}},
			Data: "confirm_work_save",
		},
	}); err != nil {
		t.Fatalf("handle confirm_work_save: %v", err)
	}
	if !strings.Contains(api.lastMessage().Text, "Сохранено в учёт работ") || !strings.Contains(api.lastMessage().Text, "добавлен в справочник") {
		t.Fatalf("expected saved + added to catalog confirmation, got %q", api.lastMessage().Text)
	}
	allWts, err := catalogSvc.List(ctx, u.ID, p1.ID, true)
	if err != nil || len(allWts) != 2 {
		t.Fatalf("expected new work type saved to catalog (total 2), got len=%d err=%v", len(allWts), err)
	}

	// 2. Switch profile to IT and create order via /neworder, then switch status and comment!
	if err := bot.HandleUpdate(ctx, api, telegram.Update{
		CallbackQuery: &telegram.CallbackQuery{
			ID: "cb2", From: tgUser, Message: &telegram.Message{Chat: telegram.Chat{ID: 555}},
			Data: fmt.Sprintf("prof:%d", p2.ID),
		},
	}); err != nil {
		t.Fatalf("handle prof callback: %v", err)
	}
	futureDeadline := time.Now().AddDate(0, 0, 10).Format("2006-01-02")
	if err := bot.HandleUpdate(ctx, api, telegram.Update{
		Message: &telegram.Message{From: tgUser, Chat: telegram.Chat{ID: 555}, Text: "/neworder Новый лендинг | ИП Иванов | " + futureDeadline + " | Срочно"},
	}); err != nil {
		t.Fatalf("handle /neworder: %v", err)
	}
	if !strings.Contains(api.lastMessage().Text, "Заказ #") || !strings.Contains(api.lastMessage().Text, "IT") {
		t.Fatalf("expected created order in IT, got %q", api.lastMessage().Text)
	}

	// Update existing order status and check /inwork quick command.
	if err := bot.HandleUpdate(ctx, api, telegram.Update{
		Message: &telegram.Message{From: tgUser, Chat: telegram.Chat{ID: 555}, Text: fmt.Sprintf("/status %d in_progress", ordDetail.Order.ID)},
	}); err != nil {
		t.Fatalf("handle /status: %v", err)
	}
	if err := bot.HandleUpdate(ctx, api, telegram.Update{
		Message: &telegram.Message{From: tgUser, Chat: telegram.Chat{ID: 555}, Text: "/inwork"},
	}); err != nil {
		t.Fatalf("handle /inwork: %v", err)
	}
	if !strings.Contains(api.lastMessage().Text, "Срочный API фикс") {
		t.Fatalf("expected /inwork to list Срочный API фикс, got %q", api.lastMessage().Text)
	}

	// Comment on order via ordcmt callback.
	if err := bot.HandleUpdate(ctx, api, telegram.Update{
		CallbackQuery: &telegram.CallbackQuery{
			ID: "cb_cmt", From: tgUser, Message: &telegram.Message{Chat: telegram.Chat{ID: 555}},
			Data: fmt.Sprintf("ordcmt:%d", ordDetail.Order.ID),
		},
	}); err != nil {
		t.Fatalf("handle ordcmt callback: %v", err)
	}
	if err := bot.HandleUpdate(ctx, api, telegram.Update{
		Message: &telegram.Message{From: tgUser, Chat: telegram.Chat{ID: 555}, Text: "Согласовали макет"},
	}); err != nil {
		t.Fatalf("handle comment text: %v", err)
	}
	updatedOrd, _ := ordersSvc.GetDetail(ctx, u.ID, ordDetail.Order.ID)
	if !strings.Contains(updatedOrd.Order.Comments, "Согласовали макет") {
		t.Fatalf("expected comment persisted, got %q", updatedOrd.Order.Comments)
	}

	// 4. Stats for all profiles via stats_prof:all callback.
	if err := bot.HandleUpdate(ctx, api, telegram.Update{
		CallbackQuery: &telegram.CallbackQuery{
			ID: "cb_stats", From: tgUser, Message: &telegram.Message{Chat: telegram.Chat{ID: 555}},
			Data: "stats_prof:all",
		},
	}); err != nil {
		t.Fatalf("handle stats callback: %v", err)
	}
	if !strings.Contains(api.lastMessage().Text, "375.00 Б̶") {
		t.Fatalf("expected 375.00 Б̶ in stats, got %q", api.lastMessage().Text)
	}

	// 3. Deadline + unfinished notification deduplication test, plus group+topic alert delivery.
	_ = settingsSvc.SetAppSetting(ctx, settings.KeyTelegramNotifyChatID, "-100999888777")
	_ = settingsSvc.SetAppSetting(ctx, settings.KeyTelegramNotifyThreadID, "42")

	// /chatid inside a group topic reports both IDs cleanly.
	if err := bot.HandleUpdate(ctx, api, telegram.Update{
		Message: &telegram.Message{From: tgUser, Chat: telegram.Chat{ID: -100999888777}, MessageThreadID: 42, Text: "/chatid@obol_bot"},
	}); err != nil {
		t.Fatalf("handle /chatid: %v", err)
	}
	lastChatIDReply := api.lastMessage()
	if lastChatIDReply.ChatID != -100999888777 || lastChatIDReply.ThreadID != 42 || !strings.Contains(lastChatIDReply.Text, "42") {
		t.Fatalf("expected /chatid reply in topic 42, got %+v", lastChatIDReply)
	}

	sent1, err := bot.CheckAndNotifyDeadlines(ctx, api, time.Now())
	if err != nil || sent1 != 1 {
		t.Fatalf("expected 1 deadline alert, got sent=%d err=%v", sent1, err)
	}
	groupAlert := api.lastMessage()
	if groupAlert.ChatID != -100999888777 || groupAlert.ThreadID != 42 {
		t.Fatalf("expected group alert delivered to (-100999888777, thread 42), got %+v", groupAlert)
	}
	sent2, err := bot.CheckAndNotifyDeadlines(ctx, api, time.Now())
	if err != nil || sent2 != 0 {
		t.Fatalf("expected 0 duplicate deadline alerts on second run, got sent=%d err=%v", sent2, err)
	}
}

func TestTelegramHTTPClientAgainstMockServer(t *testing.T) {
	var seenThreadID float64
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/getMe"):
			_ = json.NewEncoder(w).Encode(map[string]any{
				"ok":     true,
				"result": map[string]any{"id": 42, "username": "obol_mock_bot"},
			})
		case strings.HasSuffix(r.URL.Path, "/sendMessage"):
			var body map[string]any
			_ = json.NewDecoder(r.Body).Decode(&body)
			if v, ok := body["message_thread_id"].(float64); ok {
				seenThreadID = v
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"ok": true, "result": map[string]any{"message_id": 1}})
		default:
			_ = json.NewEncoder(w).Encode(map[string]any{"ok": true, "result": []any{}})
		}
	}))
	defer srv.Close()

	client := telegram.NewHTTPClientWithBase(srv.URL, "dummy-token")
	me, err := client.GetMe(context.Background())
	if err != nil || me.Username != "obol_mock_bot" {
		t.Fatalf("GetMe failed: me=%+v err=%v", me, err)
	}
	if err := client.SendMessageInTopic(context.Background(), -100123456, 77, "hello topic", nil); err != nil {
		t.Fatalf("SendMessageInTopic failed: %v", err)
	}
	if seenThreadID != 77 {
		t.Fatalf("expected message_thread_id=77 in payload, got %v", seenThreadID)
	}
}

func TestTelegramTopicIsolationAndRotating3SlotBackup(t *testing.T) {
	ctx := context.Background()
	dbPath := filepath.Join(t.TempDir(), "tg-topic-backup.sqlite")
	conn, err := db.Open(dbPath)
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer conn.Close()

	authSvc := auth.NewService(conn)
	profilesSvc := profiles.NewService(conn)
	catalogSvc := catalog.NewService(conn, profilesSvc)
	ordersSvc := orders.NewService(conn, profilesSvc)
	accrualsSvc := accruals.NewService(conn, profilesSvc)
	timesheetSvc := timesheet.NewService(conn, profilesSvc, accrualsSvc)
	analyticsSvc := analytics.NewService(conn, profilesSvc, accrualsSvc)
	settingsSvc := settings.NewService(conn, dbPath)

	srv := httpapi.NewServer(ctx, conn, authSvc, profilesSvc, catalogSvc, ordersSvc, timesheetSvc, accrualsSvc, analyticsSvc, settingsSvc, nil, nil)
	bot := telegram.NewBot(conn, srv, settingsSvc)

	u, _, _, _ := authSvc.Setup(ctx, "owner2", "secret123")
	_, _ = profilesSvc.Create(ctx, u.ID, profiles.UpsertInput{Name: "Основной"})
	linkInfo, _ := settingsSvc.GenerateTelegramLinkCode(ctx, u.ID)

	api := &mockTGAPI{}
	tgUser := &telegram.TgUser{ID: 888001, Username: "topic_owner"}
	groupID := int64(-100777888999)
	topicID := int64(55)

	// /link inside group topic must reply in topic 55, NOT General (0), and set topic defaults.
	if err := bot.HandleUpdate(ctx, api, telegram.Update{
		Message: &telegram.Message{From: tgUser, Chat: telegram.Chat{ID: groupID}, MessageThreadID: topicID, Text: "/link@obol_bot " + linkInfo.LinkCode},
	}); err != nil {
		t.Fatalf("link in topic: %v", err)
	}
	if got := api.lastMessage(); got.ChatID != groupID || got.ThreadID != topicID {
		t.Fatalf("expected /link reply in topic %d, got thread %d", topicID, got.ThreadID)
	}

	// Subsequent /stats inside topic must stay in topic 55.
	if err := bot.HandleUpdate(ctx, api, telegram.Update{
		Message: &telegram.Message{From: tgUser, Chat: telegram.Chat{ID: groupID}, MessageThreadID: topicID, Text: "/stats@obol_bot"},
	}); err != nil {
		t.Fatalf("stats in topic: %v", err)
	}
	if got := api.lastMessage(); got.ChatID != groupID || got.ThreadID != topicID {
		t.Fatalf("expected /stats reply in topic %d, got thread %d", topicID, got.ThreadID)
	}

	// Regular chatter in General (threadID=0) while topic 55 is bound must NOT spam General.
	beforeCount := len(api.sentMessages())
	if err := bot.HandleUpdate(ctx, api, telegram.Update{
		Message: &telegram.Message{From: &telegram.TgUser{ID: 1087968824, Username: "GroupAnonymousBot"}, Chat: telegram.Chat{ID: groupID}, MessageThreadID: 0, Text: "обычное сообщение в общем чате"},
	}); err != nil {
		t.Fatalf("general chatter error: %v", err)
	}
	if len(api.sentMessages()) != beforeCount {
		t.Fatalf("expected General non-command chatter to be ignored silently, got %d new messages", len(api.sentMessages())-beforeCount)
	}

	// Explicit bot command/button tapped in General by Anonymous Admin inside bound group resolves user AND replies inside topic 55!
	if err := bot.HandleUpdate(ctx, api, telegram.Update{
		Message: &telegram.Message{From: &telegram.TgUser{ID: 1087968824, Username: "GroupAnonymousBot"}, Chat: telegram.Chat{ID: groupID}, MessageThreadID: 0, Text: "📋 Заказы"},
	}); err != nil {
		t.Fatalf("general explicit button error: %v", err)
	}
	if got := api.lastMessage(); got.ChatID != groupID || got.ThreadID != topicID || strings.Contains(got.Text, "не привязан") {
		t.Fatalf("expected explicit command in bound group to resolve user and answer in topic %d, got %+v", topicID, got)
	}

	// Enable Mon/Wed/Fri scheduled backup at 21:00 with 3 rotating slots.
	enabled := true
	bTime := "21:00"
	slots := 3
	_, err = settingsSvc.Update(ctx, u.ID, settings.UpdateSettingsInput{
		TelegramBackupEnabled: &enabled,
		TelegramBackupDays:    []int{1, 3, 5},
		TelegramBackupTime:    &bTime,
		TelegramBackupSlots:   &slots,
	})
	if err != nil {
		t.Fatalf("save backup schedule: %v", err)
	}

	// Simulate 4 chronological backup runs: Mon (slot 1), dup Mon check, Tue skip, Wed (slot 2), Fri (slot 3), next Mon (overwrites slot 1)!
	mon := time.Date(2026, 12, 14, 21, 5, 0, 0, time.Local) // Monday
	tue := time.Date(2026, 12, 15, 21, 5, 0, 0, time.Local) // Tuesday
	wed := time.Date(2026, 12, 16, 21, 5, 0, 0, time.Local) // Wednesday
	fri := time.Date(2026, 12, 18, 21, 5, 0, 0, time.Local) // Friday
	nextMon := time.Date(2026, 12, 21, 21, 5, 0, 0, time.Local)

	if sent, err := bot.CheckAndSendScheduledBackup(ctx, api, mon); err != nil || !sent {
		t.Fatalf("run 1 (Mon) expected sent, sent=%v err=%v", sent, err)
	}
	// Duplicate Monday call same day must not send again.
	if sent, _ := bot.CheckAndSendScheduledBackup(ctx, api, mon.Add(10*time.Minute)); sent {
		t.Fatalf("did not expect duplicate backup on same Monday")
	}
	// Tuesday should not trigger.
	if sent, _ := bot.CheckAndSendScheduledBackup(ctx, api, tue); sent {
		t.Fatalf("did not expect backup on Tuesday")
	}
	for i, ts := range []time.Time{wed, fri} {
		if sent, err := bot.CheckAndSendScheduledBackup(ctx, api, ts); err != nil || !sent {
			t.Fatalf("run %d expected scheduled backup sent, sent=%v err=%v", i+2, sent, err)
		}
	}
	// 4th run (next Monday) overwrites slot 1 message_id = 1!
	if sent, err := bot.CheckAndSendScheduledBackup(ctx, api, nextMon); err != nil || !sent {
		t.Fatalf("4th run failed: sent=%v err=%v", sent, err)
	}
	if len(api.docs) != 4 {
		t.Fatalf("expected 4 doc operations, got %d", len(api.docs))
	}
	if api.docs[0].Edited || api.docs[1].Edited || api.docs[2].Edited || api.docs[0].ThreadID != topicID {
		t.Fatalf("expected first 3 slots to SendDocument in topic %d: %+v", topicID, api.docs[:3])
	}
	if !api.docs[3].Edited || api.docs[3].MessageID != api.docs[0].MessageID {
		t.Fatalf("expected 4th backup to overwrite slot 1 (msg %d), got %+v", api.docs[0].MessageID, api.docs[3])
	}
}

func TestTelegramAttendancePollAndCallback(t *testing.T) {
	ctx := context.Background()
	dbPath := filepath.Join(t.TempDir(), "tg-poll.sqlite")
	conn, err := db.Open(dbPath)
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer conn.Close()

	authSvc := auth.NewService(conn)
	profilesSvc := profiles.NewService(conn)
	catalogSvc := catalog.NewService(conn, profilesSvc)
	ordersSvc := orders.NewService(conn, profilesSvc)
	accrualsSvc := accruals.NewService(conn, profilesSvc)
	timesheetSvc := timesheet.NewService(conn, profilesSvc, accrualsSvc)
	analyticsSvc := analytics.NewService(conn, profilesSvc, accrualsSvc)
	settingsSvc := settings.NewService(conn, dbPath)
	srv := httpapi.NewServer(ctx, conn, authSvc, profilesSvc, catalogSvc, ordersSvc, timesheetSvc, accrualsSvc, analyticsSvc, settingsSvc, nil, nil)
	bot := telegram.NewBot(conn, srv, settingsSvc)

	u, _, _, err := authSvc.Setup(ctx, "pollowner", "secret123")
	if err != nil {
		t.Fatalf("setup user: %v", err)
	}
	cfg := profiles.DefaultSettings()
	cfg.PaymentRules.HasFixedSalary = true
	cfg.PaymentRules.UseAttendanceCalendar = true
	cfg.PaymentRules.TelegramPollEnabled = true
	cfg.PaymentRules.TelegramPollMode = "weekly"
	cfg.PaymentRules.TelegramPollWeekday = 5 // Friday
	cfg.PaymentRules.TelegramPollTime = "19:00"
	prof, err := profilesSvc.Create(ctx, u.ID, profiles.UpsertInput{Name: "Окладная работа", Settings: &cfg})
	if err != nil {
		t.Fatalf("create profile: %v", err)
	}
	if err := accrualsSvc.UpsertSalarySetting(ctx, u.ID, accruals.SalarySettingInput{ProfileID: prof.ID, BaseSalary: 2000, AutoAccrue: true}); err != nil {
		t.Fatalf("salary setting: %v", err)
	}
	linkInfo, err := settingsSvc.GenerateTelegramLinkCode(ctx, u.ID)
	if err != nil {
		t.Fatalf("link code: %v", err)
	}
	api := &mockTGAPI{}
	tgUser := &telegram.TgUser{ID: 777002, Username: "worker_by"}
	if err := bot.HandleUpdate(ctx, api, telegram.Update{
		Message: &telegram.Message{From: tgUser, Chat: telegram.Chat{ID: 555}, Text: "/link " + linkInfo.LinkCode},
	}); err != nil {
		t.Fatalf("link: %v", err)
	}

	// Friday 13.02.2026 20:00 -> poll due; week Mon 09.02 - Sun 15.02.
	now := time.Date(2026, 2, 13, 20, 0, 0, 0, time.Local)
	sent, err := bot.CheckAndNotifyAttendancePolls(ctx, api, now)
	if err != nil {
		t.Fatalf("poll check: %v", err)
	}
	if sent != 1 {
		t.Fatalf("poll sent = %d, want 1", sent)
	}
	last := api.lastMessage()
	if !strings.Contains(last.Text, "Опрос по окладу") || !strings.Contains(last.Text, "09.02.2026") {
		t.Fatalf("unexpected poll text: %q", last.Text)
	}
	if last.ChatID != 555 {
		t.Fatalf("poll chat = %d, want DM 555", last.ChatID)
	}
	// Deduplicated second run.
	sent2, _ := bot.CheckAndNotifyAttendancePolls(ctx, api, now)
	if sent2 != 0 {
		t.Fatalf("second poll sent = %d, want 0 (dedup)", sent2)
	}

	// Sick button applies sick to the whole week.
	cbData := fmt.Sprintf("att:sick:%d:2026-02-09:2026-02-15", prof.ID)
	if err := bot.HandleUpdate(ctx, api, telegram.Update{
		CallbackQuery: &telegram.CallbackQuery{ID: "cb_att1", From: tgUser, Message: &telegram.Message{Chat: telegram.Chat{ID: 555}}, Data: cbData},
	}); err != nil {
		t.Fatalf("sick callback: %v", err)
	}
	if !strings.Contains(api.lastMessage().Text, "больничный") {
		t.Fatalf("expected sick confirmation, got %q", api.lastMessage().Text)
	}
	cal, err := accrualsSvc.GetMonthCalendar(ctx, u.ID, prof.ID, "2026-02")
	if err != nil {
		t.Fatalf("calendar: %v", err)
	}
	sickDays := 0
	for _, d := range cal.Days {
		if d.Status == "sick" {
			sickDays++
		}
	}
	if sickDays != 7 {
		t.Fatalf("sick days after range apply = %d, want 7 (whole week range)", sickDays)
	}

	// "Всё по графику" clears the exceptions.
	cbOk := fmt.Sprintf("attok:%d:2026-02-09:2026-02-15", prof.ID)
	if err := bot.HandleUpdate(ctx, api, telegram.Update{
		CallbackQuery: &telegram.CallbackQuery{ID: "cb_att2", From: tgUser, Message: &telegram.Message{Chat: telegram.Chat{ID: 555}}, Data: cbOk},
	}); err != nil {
		t.Fatalf("ok callback: %v", err)
	}
	if !strings.Contains(api.lastMessage().Text, "по графику") {
		t.Fatalf("expected schedule confirmation, got %q", api.lastMessage().Text)
	}
	cal, _ = accrualsSvc.GetMonthCalendar(ctx, u.ID, prof.ID, "2026-02")
	for _, d := range cal.Days {
		if d.Status != "" {
			t.Fatalf("exception %s on %s should be cleared", d.Status, d.Date)
		}
	}
}

func TestDailyWorkReminderAndFreeWorkText(t *testing.T) {
	ctx := context.Background()
	dbPath := filepath.Join(t.TempDir(), "test.sqlite")
	conn, err := db.Open(dbPath)
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer conn.Close()

	authSvc := auth.NewService(conn)
	profSvc := profiles.NewService(conn)
	catSvc := catalog.NewService(conn, profSvc)
	ordSvc := orders.NewService(conn, profSvc)
	accSvc := accruals.NewService(conn, profSvc)
	tsSvc := timesheet.NewService(conn, profSvc, accSvc)
	anSvc := analytics.NewService(conn, profSvc, accSvc)
	setSvc := settings.NewService(conn, dbPath)
	srv := httpapi.NewServer(ctx, conn, authSvc, profSvc, catSvc, ordSvc, tsSvc, accSvc, anSvc, setSvc, nil, nil)
	bot := telegram.NewBot(conn, srv, setSvc)

	u, _, _, err := authSvc.Setup(ctx, "worker2", "secret123")
	if err != nil {
		t.Fatalf("setup user: %v", err)
	}
	cfg := profiles.DefaultSettings()
	cfg.PaymentRules.WorkdaysMask = "1111100"
	cfg.PaymentRules.WorkRemindEnabled = true
	cfg.PaymentRules.WorkRemindTime = "19:00"
	prof, err := profSvc.Create(ctx, u.ID, profiles.UpsertInput{Name: "Сервис", Settings: &cfg})
	if err != nil {
		t.Fatalf("create profile: %v", err)
	}

	linkInfo, err := setSvc.GenerateTelegramLinkCode(ctx, u.ID)
	if err != nil {
		t.Fatalf("link code: %v", err)
	}
	api := &mockTGAPI{}
	tgUser := &telegram.TgUser{ID: 777003, Username: "worker2"}
	if err := bot.HandleUpdate(ctx, api, telegram.Update{
		Message: &telegram.Message{From: tgUser, Chat: telegram.Chat{ID: 556}, Text: "/link " + linkInfo.LinkCode},
	}); err != nil {
		t.Fatalf("link: %v", err)
	}

	// Weekend (Saturday 2026-12-12 19:30) with Mon-Fri schedule -> no reminder.
	saturday := time.Date(2026, 12, 12, 19, 30, 0, 0, time.Local)
	if sent, err := bot.CheckAndNotifyDailyWorkReminder(ctx, api, saturday); err != nil || sent != 0 {
		t.Fatalf("saturday sent = %d, err = %v; want 0", sent, err)
	}

	// Monday before 19:00 -> no reminder yet.
	morning := time.Date(2026, 12, 14, 10, 0, 0, 0, time.Local)
	if sent, err := bot.CheckAndNotifyDailyWorkReminder(ctx, api, morning); err != nil || sent != 0 {
		t.Fatalf("morning sent = %d, err = %v; want 0", sent, err)
	}

	// Monday 2026-12-14 at 19:30 with no work logged today -> sends reminder.
	evening := time.Date(2026, 12, 14, 19, 30, 0, 0, time.Local)
	sent, err := bot.CheckAndNotifyDailyWorkReminder(ctx, api, evening)
	if err != nil || sent != 1 {
		t.Fatalf("evening sent = %d, err = %v; want 1", sent, err)
	}
	if !strings.Contains(api.lastMessage().Text, "Напоминание (Сервис)") {
		t.Fatalf("unexpected reminder text: %q", api.lastMessage().Text)
	}

	// Second run same day -> deduplicated.
	if sent2, _ := bot.CheckAndNotifyDailyWorkReminder(ctx, api, evening); sent2 != 0 {
		t.Fatalf("second run sent = %d, want 0", sent2)
	}

	// Click "Записать работу" -> enter free text without money.
	if err := bot.HandleUpdate(ctx, api, telegram.Update{
		CallbackQuery: &telegram.CallbackQuery{
			ID:      "cb_wl1",
			From:    tgUser,
			Message: &telegram.Message{Chat: telegram.Chat{ID: 556}},
			Data:    fmt.Sprintf("worklog_start:%d", prof.ID),
		},
	}); err != nil {
		t.Fatalf("worklog_start: %v", err)
	}
	if err := bot.HandleUpdate(ctx, api, telegram.Update{
		Message: &telegram.Message{From: tgUser, Chat: telegram.Chat{ID: 556}, Text: "Настройка сервера"},
	}); err != nil {
		t.Fatalf("free_work_text: %v", err)
	}
	if !strings.Contains(api.lastMessage().Text, "Настройка сервера") || !strings.Contains(api.lastMessage().Text, "без суммы") {
		t.Fatalf("unexpected commit confirmation: %q", api.lastMessage().Text)
	}

	// Next workday (Tuesday 2026-12-15) if work already logged -> no reminder.
	nextDay := time.Date(2026, 12, 15, 19, 30, 0, 0, time.Local)
	todayStr := nextDay.Format("2006-01-02")
	zero := 0.0
	if _, err := tsSvc.Create(ctx, u.ID, timesheet.CreateInput{
		ProfileID:  prof.ID,
		WorkDate:   todayStr,
		CustomName: "Уже записано",
		Quantity:   1,
		Unit:       "шт",
		UnitPrice:  &zero,
	}); err != nil {
		t.Fatalf("create work: %v", err)
	}
	if sent3, err := bot.CheckAndNotifyDailyWorkReminder(ctx, api, nextDay); err != nil || sent3 != 0 {
		t.Fatalf("expected 0 when work already logged, got %d (err=%v)", sent3, err)
	}

	// Wednesday marked as vacation in profile_day_statuses -> no reminder.
	wednesday := time.Date(2026, 12, 16, 19, 30, 0, 0, time.Local)
	if err := accSvc.SetDayStatuses(ctx, u.ID, accruals.DayStatusInput{
		ProfileID: prof.ID,
		WorkDate:  wednesday.Format("2006-01-02"),
		Status:    accruals.DayVacation,
	}); err != nil {
		t.Fatalf("set vacation day status: %v", err)
	}
	if sent4, err := bot.CheckAndNotifyDailyWorkReminder(ctx, api, wednesday); err != nil || sent4 != 0 {
		t.Fatalf("expected 0 on vacation day, got %d (err=%v)", sent4, err)
	}
}

type captureBackupAndFailAPI struct {
	mockTGAPI
	failSend    bool
	uploadedDoc []byte
}

func (c *captureBackupAndFailAPI) SendMessageInTopic(ctx context.Context, chatID, threadID int64, text string, rm any) error {
	if c.failSend {
		return errors.New("temporary telegram outage")
	}
	return c.mockTGAPI.SendMessageInTopic(ctx, chatID, threadID, text, rm)
}

func (c *captureBackupAndFailAPI) SendDocumentInTopic(ctx context.Context, chatID, threadID int64, filename string, content []byte, caption string) (int64, error) {
	c.uploadedDoc = append([]byte(nil), content...)
	return c.mockTGAPI.SendDocumentInTopic(ctx, chatID, threadID, filename, content, caption)
}

func TestTelegramBackupStripsSecretsAndDeadlineRetry(t *testing.T) {
	ctx := context.Background()
	dbPath := filepath.Join(t.TempDir(), "test.sqlite")
	conn, err := db.Open(dbPath)
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer conn.Close()

	authSvc := auth.NewService(conn)
	profSvc := profiles.NewService(conn)
	catSvc := catalog.NewService(conn, profSvc)
	ordSvc := orders.NewService(conn, profSvc)
	accSvc := accruals.NewService(conn, profSvc)
	tsSvc := timesheet.NewService(conn, profSvc, accSvc)
	anSvc := analytics.NewService(conn, profSvc, accSvc)
	setSvc := settings.NewService(conn, dbPath)
	srv := httpapi.NewServer(ctx, conn, authSvc, profSvc, catSvc, ordSvc, tsSvc, accSvc, anSvc, setSvc, nil, nil)
	bot := telegram.NewBot(conn, srv, setSvc)

	u, _, _, err := authSvc.Setup(ctx, "secuser", "secret123")
	if err != nil {
		t.Fatalf("setup user: %v", err)
	}
	prof, err := profSvc.Create(ctx, u.ID, profiles.UpsertInput{Name: "Main"})
	if err != nil {
		t.Fatalf("create profile: %v", err)
	}
	secretToken := "123456789:TOPSECRET_TOKEN_VALUE_XYZ"
	if err := setSvc.SetAppSetting(ctx, settings.KeyTelegramBotToken, secretToken); err != nil {
		t.Fatalf("store bot token: %v", err)
	}

	linkInfo, _ := setSvc.GenerateTelegramLinkCode(ctx, u.ID)
	tgUser := &telegram.TgUser{ID: 888001, Username: "secuser"}
	api := &captureBackupAndFailAPI{}
	if err := bot.HandleUpdate(ctx, api, telegram.Update{
		Message: &telegram.Message{From: tgUser, Chat: telegram.Chat{ID: 999}, Text: "/link " + linkInfo.LinkCode},
	}); err != nil {
		t.Fatalf("link: %v", err)
	}

	// Backup uploaded to Telegram must NOT contain the bot token or sessions.
	if _, err := bot.SendScheduledOrManualBackup(ctx, api, 999, 0, 3, true, time.Now()); err != nil {
		t.Fatalf("send backup: %v", err)
	}
	if len(api.uploadedDoc) == 0 {
		t.Fatal("expected uploaded backup bytes")
	}
	if bytes.Contains(api.uploadedDoc, []byte(secretToken)) {
		t.Fatal("Telegram backup must not contain plaintext telegram_bot_token")
	}
	copyPath := filepath.Join(t.TempDir(), "tg_backup.sqlite")
	if err := os.WriteFile(copyPath, api.uploadedDoc, 0o600); err != nil {
		t.Fatalf("write backup copy: %v", err)
	}
	copyDB, err := db.Open(copyPath)
	if err != nil {
		t.Fatalf("open backup copy: %v", err)
	}
	defer copyDB.Close()
	var sessCount int
	if err := copyDB.QueryRow(`SELECT COUNT(1) FROM sessions`).Scan(&sessCount); err != nil || sessCount != 0 {
		t.Fatalf("expected 0 sessions in Telegram backup, got %d (err=%v)", sessCount, err)
	}
	// Live DB still keeps the token intact.
	if liveTok, _ := setSvc.GetAppSetting(ctx, settings.KeyTelegramBotToken, ""); liveTok != secretToken {
		t.Fatalf("live DB bot token should be untouched, got %q", liveTok)
	}

	// Deadline alert retries on next tick if first send fails.
	dueToday := time.Now().Format("2006-01-02")
	if _, err := ordSvc.Create(ctx, u.ID, orders.CreateInput{
		ProfileID: prof.ID, Title: "Retry Order", Deadline: &dueToday, Status: "new",
	}); err != nil {
		t.Fatalf("create order: %v", err)
	}
	api.failSend = true
	if sent, err := bot.CheckAndNotifyDeadlines(ctx, api, time.Now()); err != nil || sent != 0 {
		t.Fatalf("expected 0 sent when telegram fails, got %d (err=%v)", sent, err)
	}
	api.failSend = false
	if sent, err := bot.CheckAndNotifyDeadlines(ctx, api, time.Now()); err != nil || sent != 1 {
		t.Fatalf("expected retry to deliver 1 deadline alert after failure, got %d (err=%v)", sent, err)
	}
}

func TestAppVersionUpdateReplaceableMessage(t *testing.T) {
	ctx := context.Background()
	dbPath := filepath.Join(t.TempDir(), "test.sqlite")
	conn, err := db.Open(dbPath)
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer conn.Close()
	setSvc := settings.NewService(conn, dbPath)
	bot := telegram.NewBot(conn, nil, setSvc)
	api := &mockTGAPI{}
	now := time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC)

	_ = setSvc.SetAppSetting(ctx, settings.KeyTelegramNotifyChatID, "-100555")
	_ = setSvc.SetAppSetting(ctx, settings.KeyTelegramNotifyThreadID, "42")

	// Local dev build should not spam.
	if sent, err := bot.CheckAndNotifyAppVersion(ctx, api, buildinfo.Info{Version: "dev", Commit: "local"}, now); err != nil || sent {
		t.Fatalf("expected dev/local build to skip notification, got sent=%v err=%v", sent, err)
	}

	// First real start posts one message to the UI-configured topic.
	if sent, err := bot.CheckAndNotifyAppVersion(ctx, api, buildinfo.Info{Version: "v1.1.1", Commit: "338edfb"}, now); err != nil || !sent {
		t.Fatalf("expected first start notification, got sent=%v err=%v", sent, err)
	}
	if len(api.sent) != 1 || api.sent[0].ChatID != -100555 || api.sent[0].ThreadID != 42 {
		t.Fatalf("unexpected initial message: %+v", api.sent)
	}
	if !strings.Contains(api.sent[0].Text, "v1.1.1 (338edfb)") {
		t.Fatalf("expected version label in initial message, got %q", api.sent[0].Text)
	}

	// Restarting the same build does nothing.
	if sent, err := bot.CheckAndNotifyAppVersion(ctx, api, buildinfo.Info{Version: "v1.1.1", Commit: "338edfb"}, now); err != nil || sent {
		t.Fatalf("expected same build restart to skip notification, got sent=%v err=%v", sent, err)
	}

	// Upgrading edits the exact same message in place.
	if sent, err := bot.CheckAndNotifyAppVersion(ctx, api, buildinfo.Info{Version: "v1.1.2", Commit: "a1b2c3d"}, now.Add(time.Minute)); err != nil || !sent {
		t.Fatalf("expected upgrade edit notification, got sent=%v err=%v", sent, err)
	}
	if len(api.sent) != 1 || len(api.edits) != 1 || api.edits[0].MessageID != 1 {
		t.Fatalf("expected 1 sent and 1 edit of msg 1, got sent=%d edits=%+v", len(api.sent), api.edits)
	}
	if !strings.Contains(api.edits[0].Text, "v1.1.1 (338edfb) → v1.1.2 (a1b2c3d)") {
		t.Fatalf("expected upgrade diff in edited text, got %q", api.edits[0].Text)
	}

	// If the old message was deleted, falls back to sending a new message.
	api.failEdit = true
	if sent, err := bot.CheckAndNotifyAppVersion(ctx, api, buildinfo.Info{Version: "v1.1.3", Commit: "deadbee"}, now.Add(2*time.Minute)); err != nil || !sent {
		t.Fatalf("expected fallback send after failed edit, got sent=%v err=%v", sent, err)
	}
	if len(api.sent) != 2 {
		t.Fatalf("expected 2 total sent messages after deleted-message fallback, got %d", len(api.sent))
	}
}
