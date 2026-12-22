package telegram

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/avpdev/obol/internal/catalog"
	"github.com/avpdev/obol/internal/model"
	"github.com/avpdev/obol/internal/orders"
	"github.com/avpdev/obol/internal/profiles"
	"github.com/avpdev/obol/internal/settings"
)

// BackendCaller invokes Obol Backend HTTP API endpoints on behalf of an authenticated user.
// Telegram bot delegates all reads/writes through Backend API so there is zero duplicated business logic.
type BackendCaller interface {
	CallAsUser(ctx context.Context, userID int64, method, path string, body any, out any) error
}

type userFlowState struct {
	Mode           string // confirm_work | pick_order | enter_qty | enter_custom_price | comment_order | new_order
	ProfileID      int64
	ProfileName    string
	Currency       string
	WorkTypeID     int64
	WorkName       string
	Unit           string
	UnitPrice      float64
	SaveToCatalog  bool
	OrderID        *int64
	OrderTitle     string
	Quantity       float64
	ObjectLocation string
	Comment        string
	PayoutYM       string
	PayoutKind     string
}

type Bot struct {
	db       *sql.DB
	backend  BackendCaller
	settings *settings.Service

	mu     sync.Mutex
	states map[int64]userFlowState
}

func NewBot(db *sql.DB, backend BackendCaller, settingsSvc *settings.Service) *Bot {
	return &Bot{
		db:       db,
		backend:  backend,
		settings: settingsSvc,
		states:   map[int64]userFlowState{},
	}
}

// currencySymbol renders the sign for display (BYN -> Br); codes stay ISO in storage/API.
func currencySymbol(code string) string { return model.CurrencySymbol(code) }

func mainReplyKeyboard() *ReplyKeyboardMarkup {
	return &ReplyKeyboardMarkup{
		ResizeKeyboard: true,
		Keyboard: [][]KeyboardButton{
			{{Text: "📝 Добавить работу"}, {Text: "🔨 В работе"}},
			{{Text: "📋 Заказы"}, {Text: "📊 Статистика"}, {Text: "🔀 Профиль"}},
		},
	}
}

type topicScopedAPI struct {
	base     API
	chatID   int64
	threadID int64
}

func (t topicScopedAPI) GetMe(ctx context.Context) (*BotUser, error) { return t.base.GetMe(ctx) }
func (t topicScopedAPI) GetUpdates(ctx context.Context, offset int64, timeoutSec int) ([]Update, error) {
	return t.base.GetUpdates(ctx, offset, timeoutSec)
}
func (t topicScopedAPI) SendMessage(ctx context.Context, chatID int64, text string, replyMarkup any) error {
	if chatID == t.chatID && t.threadID > 0 {
		return t.base.SendMessageInTopic(ctx, chatID, t.threadID, text, replyMarkup)
	}
	return t.base.SendMessage(ctx, chatID, text, replyMarkup)
}
func (t topicScopedAPI) SendMessageInTopic(ctx context.Context, chatID, threadID int64, text string, replyMarkup any) error {
	return t.base.SendMessageInTopic(ctx, chatID, threadID, text, replyMarkup)
}
func (t topicScopedAPI) SendMessageInTopicWithID(ctx context.Context, chatID, threadID int64, text string, replyMarkup any) (int64, error) {
	return t.base.SendMessageInTopicWithID(ctx, chatID, threadID, text, replyMarkup)
}
func (t topicScopedAPI) EditMessageText(ctx context.Context, chatID, messageID int64, text string) error {
	return t.base.EditMessageText(ctx, chatID, messageID, text)
}
func (t topicScopedAPI) SendDocumentInTopic(ctx context.Context, chatID, threadID int64, filename string, content []byte, caption string) (int64, error) {
	return t.base.SendDocumentInTopic(ctx, chatID, threadID, filename, content, caption)
}
func (t topicScopedAPI) EditMessageMediaDocument(ctx context.Context, chatID, messageID int64, filename string, content []byte, caption string) (int64, error) {
	return t.base.EditMessageMediaDocument(ctx, chatID, messageID, filename, content, caption)
}
func (t topicScopedAPI) AnswerCallbackQuery(ctx context.Context, callbackID string, text string) error {
	return t.base.AnswerCallbackQuery(ctx, callbackID, text)
}

func (b *Bot) HandleUpdate(ctx context.Context, api API, u Update) error {
	if u.CallbackQuery != nil {
		return b.handleCallback(ctx, api, u.CallbackQuery)
	}
	if u.Message == nil || u.Message.From == nil {
		return nil
	}
	return b.handleMessage(ctx, api, u.Message)
}

func isExplicitBotCommand(cmd, text string) bool {
	switch cmd {
	case "/start", "/link", "/help", "/menu", "/profile", "/inwork", "/overdue", "/orders", "/status", "/neworder", "/stats", "/work", "/attendance":
		return true
	}
	switch text {
	case "❓ Помощь", "🔀 Профиль", "🔨 В работе", "📋 Заказы", "📊 Статистика", "📝 Добавить работу":
		return true
	}
	return false
}

func (b *Bot) resolveNotifyTopic(ctx context.Context) (int64, int64) {
	chatStr, _ := b.settings.GetAppSetting(ctx, settings.KeyTelegramNotifyChatID, "")
	threadStr, _ := b.settings.GetAppSetting(ctx, settings.KeyTelegramNotifyThreadID, "")
	chatID, _ := strconv.ParseInt(strings.TrimSpace(chatStr), 10, 64)
	threadID, _ := strconv.ParseInt(strings.TrimSpace(threadStr), 10, 64)
	return chatID, threadID
}

func (b *Bot) handleMessage(ctx context.Context, api API, msg *Message) error {
	text := strings.TrimSpace(msg.Text)
	if text == "" {
		return nil
	}

	tgUserID := msg.From.ID
	chatID := msg.Chat.ID
	threadID := msg.MessageThreadID
	username := msg.From.Username

	firstToken := strings.Fields(text)[0]
	cmd := strings.ToLower(strings.SplitN(firstToken, "@", 2)[0])
	restText := strings.TrimSpace(strings.TrimPrefix(text, firstToken))

	if cmd == "/chatid" {
		info := fmt.Sprintf("Chat ID: %d", chatID)
		if threadID > 0 {
			info += fmt.Sprintf("\nТопик (Thread ID): %d", threadID)
		} else {
			info += "\nТопик (Thread ID): не задан (обычный чат / General)"
		}
		return api.SendMessageInTopic(ctx, chatID, threadID, info, nil)
	}

	replyThreadID := threadID
	notifyChatID, notifyThreadID := b.resolveNotifyTopic(ctx)
	if chatID < 0 && notifyChatID == chatID && notifyThreadID > 0 && threadID != notifyThreadID {
		if !isExplicitBotCommand(cmd, text) {
			return nil
		}
		replyThreadID = notifyThreadID
	}

	if replyThreadID > 0 {
		api = topicScopedAPI{base: api, chatID: chatID, threadID: replyThreadID}
	}

	if cmd == "/start" || cmd == "/link" {
		if restText == "" {
			return api.SendMessage(ctx, chatID, "Добро пожаловать в Obol!\nСгенерируйте код в разделе «Настройки → Telegram-бот» и отправьте:\n/link ВАШ_КОД", nil)
		}
		parts := strings.Fields(restText)
		return b.linkAccount(ctx, api, tgUserID, chatID, replyThreadID, username, parts[0])
	}

	userID, activeProfileID, err := b.lookupLinkedUserForChat(ctx, tgUserID, chatID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return api.SendMessage(ctx, chatID, "Аккаунт не привязан. Получите код в Obol («Настройки → Telegram-бот») и отправьте /link КОД.", nil)
		}
		return err
	}

	switch {
	case cmd == "/help" || cmd == "/menu" || text == "❓ Помощь":
		return api.SendMessage(ctx, chatID, b.helpText(), mainReplyKeyboard())
	case cmd == "/profile" || text == "🔀 Профиль":
		b.clearState(tgUserID)
		return b.sendProfileSelector(ctx, api, chatID, userID, activeProfileID)
	case cmd == "/inwork" || text == "🔨 В работе":
		b.clearState(tgUserID)
		return b.sendOrders(ctx, api, chatID, userID, activeProfileID, orders.StatusInProgress, "Заказы в работе:")
	case cmd == "/overdue":
		b.clearState(tgUserID)
		return b.sendOverdueOrders(ctx, api, chatID, userID, activeProfileID)
	case cmd == "/orders" || text == "📋 Заказы":
		b.clearState(tgUserID)
		return b.sendOrders(ctx, api, chatID, userID, activeProfileID, "", "Активные заказы:")
	case cmd == "/status":
		return b.handleStatusCommand(ctx, api, chatID, userID, "/status "+restText)
	case cmd == "/neworder":
		return b.handleNewOrderCommand(ctx, api, tgUserID, chatID, userID, activeProfileID, "/neworder "+restText)
	case cmd == "/attendance":
		b.clearState(tgUserID)
		return b.sendAttendancePollManually(ctx, api, chatID, userID, activeProfileID)
	case cmd == "/stats" || text == "📊 Статистика":
		ym := time.Now().Format("2006-01")
		if cmd == "/stats" && restText != "" {
			ym = strings.Fields(restText)[0]
		}
		return b.sendStats(ctx, api, chatID, userID, activeProfileID, ym)
	case (cmd == "/work" && restText == "") || text == "📝 Добавить работу":
		b.clearState(tgUserID)
		return b.sendWorkTypePrompt(ctx, api, chatID, userID, activeProfileID)
	case cmd == "/work" && restText != "":
		b.clearState(tgUserID)
		return b.handleQuickOrParsedWork(ctx, api, tgUserID, chatID, userID, activeProfileID, restText)
	}

	// Check interactive multi-step flows (commenting an order, creating an order, entering qty).
	b.mu.Lock()
	st, hasState := b.states[tgUserID]
	b.mu.Unlock()
	if hasState && !strings.HasPrefix(text, "/") {
		switch st.Mode {
		case "enter_qty":
			return b.handleQtyInput(ctx, api, tgUserID, chatID, st, text)
		case "enter_custom_price":
			return b.handleCustomPriceInput(ctx, api, tgUserID, chatID, st, text)
		case "comment_order":
			return b.commitOrderComment(ctx, api, tgUserID, chatID, userID, st, text)
		case "new_order":
			return b.commitNewOrderText(ctx, api, tgUserID, chatID, userID, st, text)
		case "payout_amount":
			return b.commitPayoutAmount(ctx, api, tgUserID, chatID, userID, st, text)
		case "free_work_text":
			return b.commitFreeWorkText(ctx, api, tgUserID, chatID, userID, st, text)
		}
	}

	// Natural text quick work logging: e.g. "Замена аккумуляторов, 5 штук, объект А"
	if !strings.HasPrefix(text, "/") {
		return b.handleQuickOrParsedWork(ctx, api, tgUserID, chatID, userID, activeProfileID, text)
	}

	return api.SendMessage(ctx, chatID, b.helpText(), mainReplyKeyboard())
}

func (b *Bot) handleCallback(ctx context.Context, api API, cb *CallbackQuery) error {
	if cb.From == nil || cb.Message == nil {
		return nil
	}
	tgUserID := cb.From.ID
	chatID := cb.Message.Chat.ID
	replyThreadID := cb.Message.MessageThreadID
	notifyChatID, notifyThreadID := b.resolveNotifyTopic(ctx)
	if chatID < 0 && notifyChatID == chatID && notifyThreadID > 0 && replyThreadID != notifyThreadID {
		replyThreadID = notifyThreadID
	}
	if replyThreadID > 0 {
		api = topicScopedAPI{base: api, chatID: chatID, threadID: replyThreadID}
	}
	userID, activeProfileID, err := b.lookupLinkedUserForChat(ctx, tgUserID, chatID)
	if err != nil {
		_ = api.AnswerCallbackQuery(ctx, cb.ID, "Аккаунт не привязан")
		return nil
	}

	data := cb.Data
	switch {
	case data == "cancel_action":
		b.clearState(tgUserID)
		_ = api.AnswerCallbackQuery(ctx, cb.ID, "Отменено")
		return api.SendMessage(ctx, chatID, "Действие отменено.", mainReplyKeyboard())

	case data == "confirm_work" || data == "confirm_work_save":
		b.mu.Lock()
		st, ok := b.states[tgUserID]
		b.mu.Unlock()
		if !ok || st.Mode != "confirm_work" {
			_ = api.AnswerCallbackQuery(ctx, cb.ID, "Черновик устарел")
			return nil
		}
		if data == "confirm_work_save" {
			st.SaveToCatalog = true
		}
		return b.commitConfirmedWork(ctx, api, cb.ID, tgUserID, chatID, userID, st)

	case strings.HasPrefix(data, "attok:") || strings.HasPrefix(data, "att:"):
		return b.handleAttendanceCallback(ctx, api, cb, userID, data)

	case strings.HasPrefix(data, "payok:") || strings.HasPrefix(data, "payedit:"):
		return b.handlePayoutCallback(ctx, api, cb, userID, data)

	case strings.HasPrefix(data, "worklog_start:") || strings.HasPrefix(data, "worklog_skip:"):
		return b.handleWorkReminderCallback(ctx, api, cb, userID, data)

	case strings.HasPrefix(data, "prof:"):
		rawID := strings.TrimPrefix(data, "prof:")
		if rawID == "all" {
			if _, err := b.db.ExecContext(ctx, `UPDATE telegram_links SET active_profile_id = NULL WHERE user_id = ?`, userID); err != nil {
				return err
			}
			_ = api.AnswerCallbackQuery(ctx, cb.ID, "Все профили")
			return api.SendMessage(ctx, chatID, "Режим: все рабочие профили.", mainReplyKeyboard())
		}
		pid, err := strconv.ParseInt(rawID, 10, 64)
		if err != nil {
			_ = api.AnswerCallbackQuery(ctx, cb.ID, "Некорректный профиль")
			return nil
		}
		var p profiles.Profile
		if err := b.backend.CallAsUser(ctx, userID, "GET", fmt.Sprintf("/api/profiles/%d", pid), nil, &p); err != nil {
			_ = api.AnswerCallbackQuery(ctx, cb.ID, "Профиль не найден")
			return nil
		}
		if _, err := b.db.ExecContext(ctx, `UPDATE telegram_links SET active_profile_id = ? WHERE user_id = ?`, pid, userID); err != nil {
			return err
		}
		_ = api.AnswerCallbackQuery(ctx, cb.ID, "Выбран: "+p.Name)
		return api.SendMessage(ctx, chatID, fmt.Sprintf("Активный профиль: %s (%s)", p.Name, currencySymbol(p.Settings.PaymentRules.Currency)), mainReplyKeyboard())

	case strings.HasPrefix(data, "wt:"):
		parts := strings.Split(strings.TrimPrefix(data, "wt:"), ":")
		if len(parts) != 2 {
			_ = api.AnswerCallbackQuery(ctx, cb.ID, "Ошибка")
			return nil
		}
		pid, _ := strconv.ParseInt(parts[0], 10, 64)
		wtID, _ := strconv.ParseInt(parts[1], 10, 64)
		wt, prof, err := b.findWorkType(ctx, userID, pid, wtID)
		if err != nil || !wt.IsActive {
			_ = api.AnswerCallbackQuery(ctx, cb.ID, "Вид работы недоступен")
			return nil
		}
		b.setState(tgUserID, userFlowState{
			Mode:        "enter_qty",
			ProfileID:   prof.ID,
			ProfileName: prof.Name,
			Currency:    prof.Settings.PaymentRules.Currency,
			WorkTypeID:  wt.ID,
			WorkName:    wt.Name,
			Unit:        wt.Unit,
			UnitPrice:   wt.UnitPrice,
		})
		_ = api.AnswerCallbackQuery(ctx, cb.ID, wt.Name)
		kb := &InlineKeyboardMarkup{
			InlineKeyboard: [][]InlineKeyboardButton{
				{
					{Text: "1 " + wt.Unit, CallbackData: "qty:1"},
					{Text: "2 " + wt.Unit, CallbackData: "qty:2"},
					{Text: "4 " + wt.Unit, CallbackData: "qty:4"},
					{Text: "8 " + wt.Unit, CallbackData: "qty:8"},
				},
				{{Text: "❌ Отмена", CallbackData: "cancel_action"}},
			},
		}
		return api.SendMessage(
			ctx,
			chatID,
			fmt.Sprintf("Профиль: %s\nРабота: %s (%.2f %s/%s)\n\nВыберите количество или введите число и объект (например: 5 объект А):", prof.Name, wt.Name, wt.UnitPrice, currencySymbol(prof.Settings.PaymentRules.Currency), wt.Unit),
			kb,
		)

	case strings.HasPrefix(data, "qty:"):
		b.mu.Lock()
		st, ok := b.states[tgUserID]
		b.mu.Unlock()
		if !ok || st.Mode != "enter_qty" {
			_ = api.AnswerCallbackQuery(ctx, cb.ID, "Сначала выберите работу")
			return nil
		}
		_ = api.AnswerCallbackQuery(ctx, cb.ID, "Проверьте данные")
		return b.handleQtyInput(ctx, api, tgUserID, chatID, st, strings.TrimPrefix(data, "qty:"))

	case strings.HasPrefix(data, "ordst:"):
		parts := strings.Split(strings.TrimPrefix(data, "ordst:"), ":")
		if len(parts) != 2 {
			_ = api.AnswerCallbackQuery(ctx, cb.ID, "Ошибка формата")
			return nil
		}
		ordID, err := strconv.ParseInt(parts[0], 10, 64)
		if err != nil {
			_ = api.AnswerCallbackQuery(ctx, cb.ID, "Ошибка ID")
			return nil
		}
		var detail orders.OrderDetail
		err = b.backend.CallAsUser(ctx, userID, "PATCH", fmt.Sprintf("/api/orders/%d/status", ordID), map[string]string{
			"status":  parts[1],
			"comment": "Обновлено через Telegram",
		}, &detail)
		if err != nil {
			_ = api.AnswerCallbackQuery(ctx, cb.ID, "Не удалось обновить")
			return api.SendMessage(ctx, chatID, "Ошибка: "+err.Error(), nil)
		}
		_ = api.AnswerCallbackQuery(ctx, cb.ID, "Статус обновлён")
		return api.SendMessage(ctx, chatID, fmt.Sprintf("Заказ #%d (%s) «%s» → статус: %s", detail.Order.ID, detail.Order.ProfileName, detail.Order.Title, statusLabelRU(detail.Order.Status)), nil)

	case strings.HasPrefix(data, "ordcmt:"):
		ordID, err := strconv.ParseInt(strings.TrimPrefix(data, "ordcmt:"), 10, 64)
		if err != nil {
			_ = api.AnswerCallbackQuery(ctx, cb.ID, "Ошибка ID")
			return nil
		}
		b.setState(tgUserID, userFlowState{
			Mode:    "comment_order",
			OrderID: &ordID,
		})
		_ = api.AnswerCallbackQuery(ctx, cb.ID, "Введите комментарий")
		return api.SendMessage(ctx, chatID, fmt.Sprintf("Отправьте текст комментария для заказа #%d:", ordID), &InlineKeyboardMarkup{
			InlineKeyboard: [][]InlineKeyboardButton{{{Text: "❌ Отмена", CallbackData: "cancel_action"}}},
		})

	case strings.HasPrefix(data, "stats_prof:"):
		rawID := strings.TrimPrefix(data, "stats_prof:")
		var pidPtr *int64
		if rawID != "all" {
			pid, err := strconv.ParseInt(rawID, 10, 64)
			if err == nil && pid > 0 {
				pidPtr = &pid
			}
		}
		_ = api.AnswerCallbackQuery(ctx, cb.ID, "Загружаю...")
		return b.sendStats(ctx, api, chatID, userID, pidPtr, time.Now().Format("2006-01"))
	}

	_ = activeProfileID
	return nil
}

func (b *Bot) linkAccount(ctx context.Context, api API, tgUserID, chatID, threadID int64, username, code string) error {
	code = strings.ToUpper(strings.TrimSpace(code))
	var userID int64
	var expiresAtStr sql.NullString
	err := b.db.QueryRowContext(ctx, `
		SELECT user_id, link_code_expires_at
		FROM telegram_links
		WHERE link_code = ?
	`, code).Scan(&userID, &expiresAtStr)
	if errors.Is(err, sql.ErrNoRows) {
		return api.SendMessage(ctx, chatID, "Код привязки не найден или устарел. Сгенерируйте новый в настройках Obol.", nil)
	}
	if err != nil {
		return err
	}

	if expiresAtStr.Valid && expiresAtStr.String != "" {
		if exp, parseErr := time.Parse(time.RFC3339, expiresAtStr.String); parseErr == nil && time.Now().UTC().After(exp) {
			return api.SendMessage(ctx, chatID, "Срок действия кода истёк. Сгенерируйте новый код в настройках Obol.", nil)
		}
	}

	var defaultProfileID sql.NullInt64
	var profs []profiles.Profile
	if err := b.backend.CallAsUser(ctx, userID, "GET", "/api/profiles", nil, &profs); err == nil && len(profs) > 0 {
		defaultProfileID = sql.NullInt64{Int64: profs[0].ID, Valid: true}
	}

	if _, err := b.db.ExecContext(ctx, `
		UPDATE telegram_links
		SET telegram_user_id = ?, telegram_chat_id = ?, telegram_username = ?,
		    active_profile_id = COALESCE(active_profile_id, ?),
		    link_code = NULL, link_code_expires_at = NULL,
		    linked_at = strftime('%Y-%m-%dT%H:%M:%SZ', 'now')
		WHERE user_id = ?
	`, tgUserID, chatID, username, defaultProfileID, userID); err != nil {
		return err
	}

	if chatID < 0 && threadID > 0 {
		_ = b.settings.SetAppSetting(ctx, settings.KeyTelegramLinkThreadID, strconv.FormatInt(threadID, 10))
		if curChat, _ := b.settings.GetAppSetting(ctx, settings.KeyTelegramNotifyChatID, ""); strings.TrimSpace(curChat) == "" {
			_ = b.settings.SetAppSetting(ctx, settings.KeyTelegramNotifyChatID, strconv.FormatInt(chatID, 10))
			_ = b.settings.SetAppSetting(ctx, settings.KeyTelegramNotifyThreadID, strconv.FormatInt(threadID, 10))
		}
	} else {
		_ = b.settings.SetAppSetting(ctx, settings.KeyTelegramLinkThreadID, "")
	}

	msg := "Telegram успешно привязан к Obol!"
	if defaultProfileID.Valid && len(profs) > 0 {
		msg += fmt.Sprintf("\nАктивный профиль: %s", profs[0].Name)
	}
	msg += "\n\n" + b.helpText()
	return api.SendMessage(ctx, chatID, msg, mainReplyKeyboard())
}

func (b *Bot) lookupLinkedUser(ctx context.Context, tgUserID int64) (int64, *int64, error) {
	var userID int64
	var activeProf sql.NullInt64
	err := b.db.QueryRowContext(ctx, `
		SELECT user_id, active_profile_id
		FROM telegram_links
		WHERE telegram_user_id = ?
	`, tgUserID).Scan(&userID, &activeProf)
	if err != nil {
		return 0, nil, err
	}
	if activeProf.Valid {
		v := activeProf.Int64
		return userID, &v, nil
	}
	return userID, nil, nil
}

func (b *Bot) lookupLinkedUserForChat(ctx context.Context, tgUserID, chatID int64) (int64, *int64, error) {
	if uid, prof, err := b.lookupLinkedUser(ctx, tgUserID); err == nil {
		return uid, prof, nil
	} else if !errors.Is(err, sql.ErrNoRows) || chatID >= 0 {
		return 0, nil, err
	}

	// Fallback inside a bound group chat (e.g. Anonymous Admin 1087968824 or group-level binding).
	var userID int64
	var activeProf sql.NullInt64
	err := b.db.QueryRowContext(ctx, `
		SELECT user_id, active_profile_id
		FROM telegram_links
		WHERE telegram_chat_id = ?
		LIMIT 1
	`, chatID).Scan(&userID, &activeProf)
	if err == nil {
		if activeProf.Valid {
			v := activeProf.Int64
			return userID, &v, nil
		}
		return userID, nil, nil
	}

	notifyChatID, _ := b.resolveNotifyTopic(ctx)
	if notifyChatID != 0 && notifyChatID == chatID {
		var count int
		var onlyUID sql.NullInt64
		if qErr := b.db.QueryRowContext(ctx, `SELECT COUNT(*), MIN(id) FROM users`).Scan(&count, &onlyUID); qErr == nil && count == 1 && onlyUID.Valid {
			return onlyUID.Int64, nil, nil
		}
	}
	return 0, nil, sql.ErrNoRows
}

func (b *Bot) resolveProfile(ctx context.Context, userID int64, activeProfileID *int64) (int64, string, error) {
	var profs []profiles.Profile
	if err := b.backend.CallAsUser(ctx, userID, "GET", "/api/profiles", nil, &profs); err != nil || len(profs) == 0 {
		return 0, "", errors.New("no profiles")
	}
	if activeProfileID != nil && *activeProfileID > 0 {
		for _, p := range profs {
			if p.ID == *activeProfileID {
				return p.ID, p.Name, nil
			}
		}
	}
	return profs[0].ID, profs[0].Name, nil
}

func (b *Bot) findWorkType(ctx context.Context, userID, profileID, wtID int64) (*catalog.WorkType, *profiles.Profile, error) {
	var p profiles.Profile
	if err := b.backend.CallAsUser(ctx, userID, "GET", fmt.Sprintf("/api/profiles/%d", profileID), nil, &p); err != nil {
		return nil, nil, err
	}
	var wts []catalog.WorkType
	if err := b.backend.CallAsUser(ctx, userID, "GET", fmt.Sprintf("/api/work-types?profile_id=%d", profileID), nil, &wts); err != nil {
		return nil, nil, err
	}
	for _, wt := range wts {
		if wt.ID == wtID {
			return &wt, &p, nil
		}
	}
	return nil, nil, errors.New("not found")
}

// CheckAndNotifyDeadlines sends deduplicated daily alerts for approaching deadlines,
// overdue orders, and unfinished tasks (orders without deadline stuck in open status).
func (b *Bot) setState(tgUserID int64, st userFlowState) {
	b.mu.Lock()
	b.states[tgUserID] = st
	b.mu.Unlock()
}

func (b *Bot) clearState(tgUserID int64) {
	b.mu.Lock()
	delete(b.states, tgUserID)
	b.mu.Unlock()
}
