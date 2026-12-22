package telegram

import (
	"context"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/avpdev/obol/internal/analytics"
	"github.com/avpdev/obol/internal/catalog"
	"github.com/avpdev/obol/internal/orders"
	"github.com/avpdev/obol/internal/profiles"
	"github.com/avpdev/obol/internal/timesheet"
)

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
