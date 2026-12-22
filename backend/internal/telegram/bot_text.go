package telegram

import (
	"regexp"
	"strconv"
	"strings"

	"github.com/avpdev/obol/internal/orders"
)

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
