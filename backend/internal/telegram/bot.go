package telegram

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log"
	"net/url"
	"os"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/avpdev/obol/internal/analytics"
	"github.com/avpdev/obol/internal/catalog"
	"github.com/avpdev/obol/internal/model"
	"github.com/avpdev/obol/internal/orders"
	"github.com/avpdev/obol/internal/profiles"
	"github.com/avpdev/obol/internal/settings"
	"github.com/avpdev/obol/internal/timesheet"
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

func (b *Bot) handleQuickOrParsedWork(ctx context.Context, api API, tgUserID, chatID, userID int64, activeProfileID *int64, text string) error {
	var profs []profiles.Profile
	if err := b.backend.CallAsUser(ctx, userID, "GET", "/api/profiles", nil, &profs); err != nil {
		return err
	}
	if len(profs) == 0 {
		return api.SendMessage(ctx, chatID, "Нет активных рабочих профилей. Создайте профиль в веб-приложении Obol.", mainReplyKeyboard())
	}

	// Quick numeric ID syntax: "<work_type_id> <qty> [comment]"
	fields := strings.Fields(text)
	if len(fields) >= 2 {
		if wtID, err1 := strconv.ParseInt(fields[0], 10, 64); err1 == nil {
			if qty, err2 := strconv.ParseFloat(strings.ReplaceAll(fields[1], ",", "."), 64); err2 == nil && qty > 0 {
				pid, _, err := b.resolveProfile(ctx, userID, activeProfileID)
				if err == nil {
					if wt, prof, err := b.findWorkType(ctx, userID, pid, wtID); err == nil && wt.IsActive {
						comment := ""
						if len(fields) > 2 {
							comment = strings.Join(fields[2:], " ")
						}
						st := userFlowState{
							Mode:        "confirm_work",
							ProfileID:   prof.ID,
							ProfileName: prof.Name,
							Currency:    prof.Settings.PaymentRules.Currency,
							WorkTypeID:  wt.ID,
							WorkName:    wt.Name,
							Unit:        wt.Unit,
							UnitPrice:   wt.UnitPrice,
							Quantity:    qty,
							Comment:     comment,
						}
						b.setState(tgUserID, st)
						return b.sendWorkConfirmation(ctx, api, chatID, st)
					}
				}
			}
		}
	}

	// Natural text parser: e.g. "Замена аккумуляторов, 5 штук, объект А"
	parsed := parseNaturalWorkText(text)
	if parsed.Query == "" || parsed.Qty <= 0 {
		return api.SendMessage(
			ctx,
			chatID,
			"Не удалось распознать количество или вид работы.\nПример: «Замена аккумуляторов, 5 штук, объект А» или нажмите «📝 Добавить работу».",
			mainReplyKeyboard(),
		)
	}

	type candidate struct {
		prof  profiles.Profile
		wt    catalog.WorkType
		score int
	}
	var matches []candidate
	for _, p := range profs {
		var wts []catalog.WorkType
		if err := b.backend.CallAsUser(ctx, userID, "GET", fmt.Sprintf("/api/work-types?profile_id=%d&active_only=true", p.ID), nil, &wts); err != nil {
			continue
		}
		for _, wt := range wts {
			score := scoreWorkMatch(parsed.Query, wt.Name)
			if score > 0 {
				if activeProfileID != nil && *activeProfileID == p.ID {
					score += 5
				}
				matches = append(matches, candidate{prof: p, wt: wt, score: score})
			}
		}
	}

	if len(matches) == 0 {
		targetProf := profs[0]
		if activeProfileID != nil {
			for _, p := range profs {
				if p.ID == *activeProfileID {
					targetProf = p
					break
				}
			}
		}
		unit := parsed.Unit
		if unit == "" {
			unit = "шт"
		}
		b.setState(tgUserID, userFlowState{
			Mode:           "enter_custom_price",
			ProfileID:      targetProf.ID,
			ProfileName:    targetProf.Name,
			Currency:       targetProf.Settings.PaymentRules.Currency,
			WorkTypeID:     0,
			WorkName:       parsed.Query,
			Unit:           unit,
			Quantity:       parsed.Qty,
			ObjectLocation: parsed.Location,
		})
		kb := &InlineKeyboardMarkup{
			InlineKeyboard: [][]InlineKeyboardButton{{{Text: "❌ Отмена", CallbackData: "cancel_action"}}},
		}
		return api.SendMessage(
			ctx,
			chatID,
			fmt.Sprintf(
				"Вид работы «%s» не найден в справочниках.\nЗапишем в профиль «%s» (%.2f %s).\nУкажите цену за 1 %s (%s), например: 50 (или 0):",
				parsed.Query, targetProf.Name, parsed.Qty, unit, unit, currencySymbol(targetProf.Settings.PaymentRules.Currency),
			),
			kb,
		)
	}

	// Sort best match first.
	best := matches[0]
	for _, m := range matches[1:] {
		if m.score > best.score {
			best = m
		}
	}

	// Check if multiple profiles have strong ambiguous matches without active profile tie-breaker.
	if len(matches) > 1 {
		var distinctRows [][]InlineKeyboardButton
		topScore := best.score
		ambiguousCount := 0
		for _, m := range matches {
			if m.score >= topScore-2 {
				ambiguousCount++
				distinctRows = append(distinctRows, []InlineKeyboardButton{{
					Text:         fmt.Sprintf("%s → %s (%.2f %s/%s)", m.prof.Name, m.wt.Name, m.wt.UnitPrice, currencySymbol(m.prof.Settings.PaymentRules.Currency), m.wt.Unit),
					CallbackData: fmt.Sprintf("wt:%d:%d", m.prof.ID, m.wt.ID),
				}})
			}
		}
		if ambiguousCount > 1 && activeProfileID == nil {
			distinctRows = append(distinctRows, []InlineKeyboardButton{{Text: "❌ Отмена", CallbackData: "cancel_action"}})
			return api.SendMessage(ctx, chatID, "Найдено несколько подходящих профилей/работ. Уточните выбор:", &InlineKeyboardMarkup{InlineKeyboard: distinctRows})
		}
	}

	st := userFlowState{
		Mode:           "confirm_work",
		ProfileID:      best.prof.ID,
		ProfileName:    best.prof.Name,
		Currency:       best.prof.Settings.PaymentRules.Currency,
		WorkTypeID:     best.wt.ID,
		WorkName:       best.wt.Name,
		Unit:           best.wt.Unit,
		UnitPrice:      best.wt.UnitPrice,
		Quantity:       parsed.Qty,
		ObjectLocation: parsed.Location,
	}
	b.setState(tgUserID, st)
	return b.sendWorkConfirmation(ctx, api, chatID, st)
}

func (b *Bot) handleQtyInput(ctx context.Context, api API, tgUserID, chatID int64, st userFlowState, input string) error {
	parts := strings.Fields(strings.TrimSpace(input))
	if len(parts) == 0 {
		return nil
	}
	qty, err := strconv.ParseFloat(strings.ReplaceAll(parts[0], ",", "."), 64)
	if err != nil || qty <= 0 {
		return api.SendMessage(ctx, chatID, "Укажите положительное число, например: 5 объект А", nil)
	}
	rest := strings.TrimSpace(strings.Join(parts[1:], " "))
	st.Mode = "confirm_work"
	st.Quantity = qty
	st.ObjectLocation = rest
	b.setState(tgUserID, st)
	return b.sendWorkConfirmation(ctx, api, chatID, st)
}

func (b *Bot) handleCustomPriceInput(ctx context.Context, api API, tgUserID, chatID int64, st userFlowState, input string) error {
	val := strings.TrimSpace(strings.ReplaceAll(input, ",", "."))
	fields := strings.Fields(val)
	if len(fields) == 0 {
		return nil
	}
	price, err := strconv.ParseFloat(fields[0], 64)
	if err != nil || price < 0 {
		return api.SendMessage(ctx, chatID, "Укажите корректную цену (число >= 0), например: 50", nil)
	}
	st.Mode = "confirm_work"
	st.UnitPrice = price
	b.setState(tgUserID, st)
	return b.sendWorkConfirmation(ctx, api, chatID, st)
}

func (b *Bot) sendWorkConfirmation(ctx context.Context, api API, chatID int64, st userFlowState) error {
	total := st.Quantity * st.UnitPrice
	workLabel := st.WorkName
	if st.WorkTypeID == 0 {
		workLabel += " (разовая работа)"
	}
	lines := []string{
		"Подтвердите запись в учёт работ:",
		fmt.Sprintf("• Профиль: %s", st.ProfileName),
		fmt.Sprintf("• Вид работы: %s", workLabel),
		fmt.Sprintf("• Количество: %.2f %s × %.2f %s = %.2f %s", st.Quantity, st.Unit, st.UnitPrice, currencySymbol(st.Currency), total, currencySymbol(st.Currency)),
	}
	if st.ObjectLocation != "" {
		lines = append(lines, fmt.Sprintf("• Объект: %s", st.ObjectLocation))
	}
	if st.Comment != "" {
		lines = append(lines, fmt.Sprintf("• Комментарий: %s", st.Comment))
	}
	rows := [][]InlineKeyboardButton{
		{
			{Text: "✅ Подтвердить и сохранить", CallbackData: "confirm_work"},
			{Text: "❌ Отмена", CallbackData: "cancel_action"},
		},
	}
	if st.WorkTypeID == 0 {
		rows = append(rows, []InlineKeyboardButton{
			{Text: "💾 Сохранить + добавить в справочник", CallbackData: "confirm_work_save"},
		})
	}
	kb := &InlineKeyboardMarkup{InlineKeyboard: rows}
	return api.SendMessage(ctx, chatID, strings.Join(lines, "\n"), kb)
}

func (b *Bot) commitConfirmedWork(ctx context.Context, api API, cbID string, tgUserID, chatID, userID int64, st userFlowState) error {
	input := timesheet.CreateInput{
		ProfileID:      st.ProfileID,
		WorkTypeID:     st.WorkTypeID,
		OrderID:        st.OrderID,
		WorkDate:       time.Now().Format("2006-01-02"),
		ObjectLocation: st.ObjectLocation,
		Quantity:       st.Quantity,
		Comment:        st.Comment,
	}
	if st.WorkTypeID == 0 {
		unitPrice := st.UnitPrice
		input.CustomName = st.WorkName
		input.Unit = st.Unit
		input.UnitPrice = &unitPrice
		input.SaveToCatalog = st.SaveToCatalog
	}
	var entry timesheet.WorkEntry
	err := b.backend.CallAsUser(ctx, userID, "POST", "/api/work-entries", input, &entry)
	b.clearState(tgUserID)
	if err != nil {
		_ = api.AnswerCallbackQuery(ctx, cbID, "Ошибка сохранения")
		return api.SendMessage(ctx, chatID, "Не удалось сохранить запись: "+err.Error(), mainReplyKeyboard())
	}
	_ = api.AnswerCallbackQuery(ctx, cbID, "Сохранено!")
	extra := ""
	if st.SaveToCatalog {
		extra = "\n📌 Вид работы добавлен в справочник профиля."
	}
	return api.SendMessage(
		ctx,
		chatID,
		fmt.Sprintf("✅ Сохранено в учёт работ (%s):\n%s: %.2f %s × %.2f = %.2f %s%s", entry.ProfileName, entry.WorkTypeName, entry.Quantity, entry.Unit, entry.UnitPrice, entry.Total, currencySymbol(st.Currency), extra),
		mainReplyKeyboard(),
	)
}

func (b *Bot) sendWorkTypePrompt(ctx context.Context, api API, chatID, userID int64, activeProfileID *int64) error {
	pid, profName, err := b.resolveProfile(ctx, userID, activeProfileID)
	if err != nil {
		return api.SendMessage(ctx, chatID, "Сначала создайте рабочий профиль в веб-приложении Obol.", mainReplyKeyboard())
	}
	var wts []catalog.WorkType
	if err := b.backend.CallAsUser(ctx, userID, "GET", fmt.Sprintf("/api/work-types?profile_id=%d&active_only=true", pid), nil, &wts); err != nil {
		return err
	}
	if len(wts) == 0 {
		return api.SendMessage(ctx, chatID, fmt.Sprintf("В профиле «%s» нет активных видов работ.", profName), mainReplyKeyboard())
	}

	var rows [][]InlineKeyboardButton
	for _, item := range wts {
		rows = append(rows, []InlineKeyboardButton{{
			Text:         fmt.Sprintf("%s (%.2f/%s)", item.Name, item.UnitPrice, item.Unit),
			CallbackData: fmt.Sprintf("wt:%d:%d", pid, item.ID),
		}})
	}
	return api.SendMessage(
		ctx,
		chatID,
		fmt.Sprintf("Профиль «%s». Выберите вид работы или просто напишите сообщением, например:\n«%s, 2 %s, объект А»", profName, wts[0].Name, wts[0].Unit),
		&InlineKeyboardMarkup{InlineKeyboard: rows},
	)
}

func (b *Bot) sendProfileSelector(ctx context.Context, api API, chatID, userID int64, activeProfileID *int64) error {
	var profs []profiles.Profile
	if err := b.backend.CallAsUser(ctx, userID, "GET", "/api/profiles", nil, &profs); err != nil {
		return err
	}
	if len(profs) == 0 {
		return api.SendMessage(ctx, chatID, "Нет активных рабочих профилей. Создайте профиль в PWA Obol.", mainReplyKeyboard())
	}

	var rows [][]InlineKeyboardButton
	allPrefix := ""
	if activeProfileID == nil {
		allPrefix = "✓ "
	}
	rows = append(rows, []InlineKeyboardButton{{
		Text:         allPrefix + "Все профили (для просмотра)",
		CallbackData: "prof:all",
	}})
	for _, p := range profs {
		prefix := ""
		if activeProfileID != nil && *activeProfileID == p.ID {
			prefix = "✓ "
		}
		rows = append(rows, []InlineKeyboardButton{{
			Text:         fmt.Sprintf("%s%s (%s)", prefix, p.Name, currencySymbol(p.Settings.PaymentRules.Currency)),
			CallbackData: fmt.Sprintf("prof:%d", p.ID),
		}})
	}
	return api.SendMessage(ctx, chatID, "Выберите активный рабочий профиль:", &InlineKeyboardMarkup{InlineKeyboard: rows})
}

func (b *Bot) sendOrders(ctx context.Context, api API, chatID, userID int64, activeProfileID *int64, statusFilter, header string) error {
	qs := url.Values{}
	if activeProfileID != nil && *activeProfileID > 0 {
		qs.Set("profile_id", strconv.FormatInt(*activeProfileID, 10))
	}
	if statusFilter != "" {
		qs.Set("status", statusFilter)
	}
	var list []orders.Order
	if err := b.backend.CallAsUser(ctx, userID, "GET", "/api/orders?"+qs.Encode(), nil, &list); err != nil {
		return err
	}
	var open []orders.Order
	for _, o := range list {
		if o.Status != orders.StatusCompleted && o.Status != orders.StatusCancelled {
			open = append(open, o)
		}
	}
	if len(open) == 0 {
		return api.SendMessage(ctx, chatID, "Подходящих активных заказов нет.", mainReplyKeyboard())
	}

	var lines []string
	var buttons [][]InlineKeyboardButton
	limit := 6
	if len(open) < limit {
		limit = len(open)
	}
	for _, o := range open[:limit] {
		dl := "без срока"
		if o.Deadline != nil {
			dl = *o.Deadline
			if o.IsOverdue {
				dl += " ⚠ ПРОСРОЧЕН"
			}
		}
		lines = append(lines, fmt.Sprintf("#%d [%s · %s] %s (%s) — %s", o.ID, o.ProfileName, statusLabelRU(o.Status), o.Title, o.ClientName, dl))
		buttons = append(buttons, []InlineKeyboardButton{
			{Text: fmt.Sprintf("#%d ▶ В работе", o.ID), CallbackData: fmt.Sprintf("ordst:%d:in_progress", o.ID)},
			{Text: fmt.Sprintf("#%d ✅ Выполнен", o.ID), CallbackData: fmt.Sprintf("ordst:%d:completed", o.ID)},
			{Text: fmt.Sprintf("#%d 💬", o.ID), CallbackData: fmt.Sprintf("ordcmt:%d", o.ID)},
		})
	}
	return api.SendMessage(ctx, chatID, header+"\n"+strings.Join(lines, "\n"), &InlineKeyboardMarkup{InlineKeyboard: buttons})
}

func (b *Bot) sendOverdueOrders(ctx context.Context, api API, chatID, userID int64, activeProfileID *int64) error {
	qs := url.Values{"overdue": {"true"}}
	if activeProfileID != nil && *activeProfileID > 0 {
		qs.Set("profile_id", strconv.FormatInt(*activeProfileID, 10))
	}
	var list []orders.Order
	if err := b.backend.CallAsUser(ctx, userID, "GET", "/api/orders?"+qs.Encode(), nil, &list); err != nil {
		return err
	}
	if len(list) == 0 {
		return api.SendMessage(ctx, chatID, "Просроченных заказов нет.", mainReplyKeyboard())
	}
	var lines []string
	for _, o := range list {
		dl := ""
		if o.Deadline != nil {
			dl = *o.Deadline
		}
		lines = append(lines, fmt.Sprintf("⚠ #%d [%s] %s — срок %s", o.ID, o.ProfileName, o.Title, dl))
	}
	return api.SendMessage(ctx, chatID, "Просроченные заказы:\n"+strings.Join(lines, "\n"), mainReplyKeyboard())
}

func (b *Bot) handleStatusCommand(ctx context.Context, api API, chatID, userID int64, text string) error {
	parts := strings.Fields(text)
	if len(parts) < 3 {
		return api.SendMessage(ctx, chatID, "Формат: /status <ID заказа> <new|in_progress|pending|completed|cancelled>", nil)
	}
	ordID, err := strconv.ParseInt(parts[1], 10, 64)
	if err != nil {
		return api.SendMessage(ctx, chatID, "Некорректный ID заказа", nil)
	}
	var detail orders.OrderDetail
	err = b.backend.CallAsUser(ctx, userID, "PATCH", fmt.Sprintf("/api/orders/%d/status", ordID), map[string]string{
		"status":  parts[2],
		"comment": "Изменено в Telegram",
	}, &detail)
	if err != nil {
		return api.SendMessage(ctx, chatID, "Ошибка: "+err.Error(), nil)
	}
	return api.SendMessage(ctx, chatID, fmt.Sprintf("Заказ #%d (%s) «%s» → %s", detail.Order.ID, detail.Order.ProfileName, detail.Order.Title, statusLabelRU(detail.Order.Status)), nil)
}

func (b *Bot) handleNewOrderCommand(ctx context.Context, api API, tgUserID, chatID, userID int64, activeProfileID *int64, text string) error {
	pid, profName, err := b.resolveProfile(ctx, userID, activeProfileID)
	if err != nil {
		return api.SendMessage(ctx, chatID, "Сначала выберите рабочий профиль (/profile).", mainReplyKeyboard())
	}
	body := strings.TrimSpace(strings.TrimPrefix(text, "/neworder"))
	if body == "" {
		b.setState(tgUserID, userFlowState{Mode: "new_order", ProfileID: pid, ProfileName: profName})
		return api.SendMessage(
			ctx,
			chatID,
			fmt.Sprintf("Новый заказ в профиль «%s».\nОтправьте данные через «|»:\nНазвание | Клиент | YYYY-MM-DD | Комментарий\n(достаточно одного названия)", profName),
			&InlineKeyboardMarkup{InlineKeyboard: [][]InlineKeyboardButton{{{Text: "❌ Отмена", CallbackData: "cancel_action"}}}},
		)
	}
	return b.commitNewOrderText(ctx, api, tgUserID, chatID, userID, userFlowState{ProfileID: pid, ProfileName: profName}, body)
}

func (b *Bot) commitNewOrderText(ctx context.Context, api API, tgUserID, chatID, userID int64, st userFlowState, text string) error {
	parts := strings.Split(text, "|")
	title := strings.TrimSpace(parts[0])
	if title == "" {
		return api.SendMessage(ctx, chatID, "Название заказа не может быть пустым.", nil)
	}
	payload := map[string]any{
		"profile_id": st.ProfileID,
		"title":      title,
		"status":     orders.StatusNew,
	}
	if len(parts) > 1 && strings.TrimSpace(parts[1]) != "" {
		payload["client_name"] = strings.TrimSpace(parts[1])
	}
	if len(parts) > 2 && strings.TrimSpace(parts[2]) != "" {
		payload["deadline"] = strings.TrimSpace(parts[2])
	}
	if len(parts) > 3 && strings.TrimSpace(parts[3]) != "" {
		payload["comments"] = strings.TrimSpace(parts[3])
	}

	var detail orders.OrderDetail
	err := b.backend.CallAsUser(ctx, userID, "POST", "/api/orders", payload, &detail)
	b.clearState(tgUserID)
	if err != nil {
		return api.SendMessage(ctx, chatID, "Не удалось создать заказ: "+err.Error(), mainReplyKeyboard())
	}
	return api.SendMessage(
		ctx,
		chatID,
		fmt.Sprintf("✅ Заказ #%d создан (%s):\n%s", detail.Order.ID, detail.Order.ProfileName, detail.Order.Title),
		mainReplyKeyboard(),
	)
}

func (b *Bot) commitOrderComment(ctx context.Context, api API, tgUserID, chatID, userID int64, st userFlowState, commentText string) error {
	if st.OrderID == nil {
		b.clearState(tgUserID)
		return nil
	}
	var detail orders.OrderDetail
	if err := b.backend.CallAsUser(ctx, userID, "GET", fmt.Sprintf("/api/orders/%d", *st.OrderID), nil, &detail); err != nil {
		b.clearState(tgUserID)
		return api.SendMessage(ctx, chatID, "Заказ не найден", mainReplyKeyboard())
	}
	nextComments := strings.TrimSpace(detail.Order.Comments)
	if nextComments != "" {
		nextComments += "\n"
	}
	nextComments += fmt.Sprintf("[%s] %s", time.Now().Format("02.01 15:04"), commentText)

	var updated orders.OrderDetail
	err := b.backend.CallAsUser(ctx, userID, "PUT", fmt.Sprintf("/api/orders/%d", *st.OrderID), map[string]any{
		"comments": nextComments,
	}, &updated)
	b.clearState(tgUserID)
	if err != nil {
		return api.SendMessage(ctx, chatID, "Ошибка сохранения комментария: "+err.Error(), mainReplyKeyboard())
	}
	return api.SendMessage(ctx, chatID, fmt.Sprintf("💬 Комментарий добавлен к заказу #%d «%s».", updated.Order.ID, updated.Order.Title), mainReplyKeyboard())
}

func (b *Bot) sendStats(ctx context.Context, api API, chatID, userID int64, activeProfileID *int64, ym string) error {
	qs := url.Values{
		"month": {ym},
		"date":  {time.Now().Format("2006-01-02")},
	}
	if activeProfileID != nil && *activeProfileID > 0 {
		qs.Set("profile_id", strconv.FormatInt(*activeProfileID, 10))
	}
	var dash analytics.DashboardResponse
	if err := b.backend.CallAsUser(ctx, userID, "GET", "/api/analytics/dashboard?"+qs.Encode(), nil, &dash); err != nil {
		return api.SendMessage(ctx, chatID, "Ошибка аналитики: "+err.Error(), nil)
	}

	var profs []profiles.Profile
	_ = b.backend.CallAsUser(ctx, userID, "GET", "/api/profiles", nil, &profs)

	scope := "Все профили"
	if activeProfileID != nil {
		for _, p := range profs {
			if p.ID == *activeProfileID {
				scope = p.Name
				break
			}
		}
	}

	var msg string
	if dash.MixedCurrencies && (activeProfileID == nil || *activeProfileID == 0) {
		var curLines []string
		for _, ct := range dash.CurrencyTotals {
			curLines = append(curLines, fmt.Sprintf("• %s: %.2f (работы %.2f + оклад %.2f + начисл. %.2f)", currencySymbol(ct.Currency), ct.Total, ct.Works, ct.Salary, ct.Accruals))
		}
		msg = fmt.Sprintf(
			"Статистика Obol (%s · %s):\n%s\n\nВыполнено работ: %d зап.\nЗаказы: %d активных · %d ожидают · %d просрочено",
			scope, dash.YearMonth, strings.Join(curLines, "\n"),
			dash.Totals.EntriesCount, dash.OrdersSummary.ActiveCount, dash.OrdersSummary.PendingCount, dash.OrdersSummary.OverdueCount,
		)
	} else {
		msg = fmt.Sprintf(
			"Статистика Obol (%s · %s):\nИтого: %.2f %s\n• Работы: %.2f %s (%d зап.)\n• Оклад: %.2f %s\n• Начисления: %.2f %s\n\nЗаказы: %d активных · %d ожидают · %d просрочено",
			scope, dash.YearMonth,
			dash.Totals.Total, currencySymbol(dash.Currency),
			dash.Totals.Works, currencySymbol(dash.Currency), dash.Totals.EntriesCount,
			dash.Totals.Salary, currencySymbol(dash.Currency),
			dash.Totals.Accruals, currencySymbol(dash.Currency),
			dash.OrdersSummary.ActiveCount, dash.OrdersSummary.PendingCount, dash.OrdersSummary.OverdueCount,
		)
	}

	var kbRows [][]InlineKeyboardButton
	var row []InlineKeyboardButton
	row = append(row, InlineKeyboardButton{Text: "Все профили", CallbackData: "stats_prof:all"})
	for _, p := range profs {
		row = append(row, InlineKeyboardButton{Text: p.Name, CallbackData: fmt.Sprintf("stats_prof:%d", p.ID)})
		if len(row) == 2 {
			kbRows = append(kbRows, row)
			row = nil
		}
	}
	if len(row) > 0 {
		kbRows = append(kbRows, row)
	}

	return api.SendMessage(ctx, chatID, msg, &InlineKeyboardMarkup{InlineKeyboard: kbRows})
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

func (b *Bot) helpText() string {
	return "Команды Obol:\n• Напишите: «Замена аккумулятора, 5 шт, объект А» — быстрая запись с подтверждением\n• /work — выбрать работу из справочника\n• /neworder — создать заказ\n• /orders — активные заказы\n• /inwork — заказы со статусом «В работе»\n• /overdue — просроченные заказы\n• /status ID СТАТУС — сменить статус\n• /stats [YYYY-MM] — статистика\n• /profile — сменить рабочий профиль"
}

func statusLabelRU(s string) string {
	switch s {
	case orders.StatusNew:
		return "Новый"
	case orders.StatusInProgress:
		return "В работе"
	case orders.StatusPending:
		return "Ожидает"
	case orders.StatusCompleted:
		return "Выполнен"
	case orders.StatusCancelled:
		return "Отменён"
	default:
		return s
	}
}

type parsedWorkText struct {
	Query    string
	Qty      float64
	Unit     string
	Location string
}

var qtyPattern = regexp.MustCompile(`(?i)(\d+(?:[.,]\d+)?)\s*(шт(?:ук|уки|ука)?|ч(?:ас|аса|асов)?|м(?:етр|етра|етров)?|дн(?:ей|я)?|день|точ(?:ка|ки|ек)|заяв(?:ка|ки|ок)|ед\.?)?`)

func normalizeUnit(raw string) string {
	u := strings.ToLower(strings.TrimSpace(strings.TrimSuffix(raw, ".")))
	switch {
	case strings.HasPrefix(u, "шт"):
		return "шт"
	case strings.HasPrefix(u, "ч"):
		return "ч"
	case strings.HasPrefix(u, "м"):
		return "м"
	case strings.HasPrefix(u, "дн") || u == "день":
		return "день"
	case strings.HasPrefix(u, "точ"):
		return "точка"
	case strings.HasPrefix(u, "заяв"):
		return "заявка"
	case strings.HasPrefix(u, "ед"):
		return "ед"
	default:
		return "шт"
	}
}

func parseNaturalWorkText(raw string) parsedWorkText {
	raw = strings.TrimSpace(raw)
	loc := qtyPattern.FindStringIndex(raw)
	if loc == nil {
		return parsedWorkText{}
	}
	sub := qtyPattern.FindStringSubmatch(raw[loc[0]:loc[1]])
	if len(sub) < 2 {
		return parsedWorkText{}
	}
	qty, err := strconv.ParseFloat(strings.ReplaceAll(sub[1], ",", "."), 64)
	if err != nil || qty <= 0 {
		return parsedWorkText{}
	}
	unitRaw := ""
	if len(sub) >= 3 {
		unitRaw = sub[2]
	}

	before := strings.Trim(raw[:loc[0]], " ,;:-")
	after := strings.Trim(raw[loc[1]:], " ,;:-")
	return parsedWorkText{
		Query:    before,
		Qty:      qty,
		Unit:     normalizeUnit(unitRaw),
		Location: after,
	}
}

func scoreWorkMatch(query, candidateName string) int {
	q := strings.ToLower(strings.TrimSpace(query))
	c := strings.ToLower(strings.TrimSpace(candidateName))
	if q == "" || c == "" {
		return 0
	}
	if q == c {
		return 100
	}
	if strings.Contains(c, q) || strings.Contains(q, c) {
		return 60
	}
	// Compare word stems (first 5 runes) so plural/case endings like "аккумуляторов" match "аккумулятор".
	qWords := strings.Fields(q)
	hits := 0
	for _, qw := range qWords {
		stem := runePrefix(qw, 5)
		if len([]rune(stem)) < 3 {
			continue
		}
		if strings.Contains(c, stem) {
			hits++
		}
	}
	if hits == 0 {
		return 0
	}
	return hits * 25
}

func runePrefix(s string, maxRunes int) string {
	r := []rune(s)
	if len(r) <= maxRunes {
		return s
	}
	return string(r[:maxRunes])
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
