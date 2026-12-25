package settings

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/csv"
	"errors"
	"fmt"
	"html"
	"math"
	"strings"
	"time"

	"github.com/avpdev/obol/internal/model"
)

// WorksExportFilter specifies the date range, profile scope, and display options for exported work reports.
type WorksExportFilter struct {
	FromDate  string
	ToDate    string
	Month     string
	ProfileID *int64
	ShowMoney bool
}

type worksExportRow struct {
	WorkDate       string
	ProfileName    string
	OrderTitle     string
	WorkTypeName   string
	ObjectLocation string
	Quantity       float64
	Unit           string
	UnitPriceCents int64
	TotalCents     int64
	Currency       string
	Comment        string
	IsPaid         bool
}

type exportGroup struct {
	Name          string
	Unit          string
	Currency      string
	Count         int
	Quantity      float64
	TotalCents    int64
}

type exportCurrencySum struct {
	Currency    string
	TotalCents  int64
	PaidCents   int64
	UnpaidCents int64
}

type worksExportBundle struct {
	StartDate     string
	EndDate       string
	ProfileLabel  string
	Rows          []worksExportRow
	Groups        []exportGroup
	CurrencySums  []exportCurrencySum
	TotalQuantity float64
	SingleProfile bool
	ShowMoney     bool
	GeneratedAt   time.Time
}

// ResolveExportDateRange validates from/to dates (or falls back to month bounds).
func ResolveExportDateRange(fromDate, toDate, yearMonth string) (startDate, endDate string, err error) {
	f := strings.TrimSpace(fromDate)
	t := strings.TrimSpace(toDate)
	if f == "" && t == "" {
		start, end, _, merr := model.MonthBounds(yearMonth)
		return start, end, merr
	}
	if f == "" || t == "" {
		return "", "", model.NewValidationError("укажите обе даты периода (с и по)")
	}
	start, err := model.ValidateDate(f)
	if err != nil {
		return "", "", err
	}
	end, err := model.ValidateDate(t)
	if err != nil {
		return "", "", err
	}
	sd, _ := time.Parse("2006-01-02", start)
	ed, _ := time.Parse("2006-01-02", end)
	if ed.Before(sd) {
		return "", "", model.NewValidationError("конечная дата раньше начальной")
	}
	if ed.Sub(sd) > 732*24*time.Hour {
		return "", "", model.NewValidationError("период выгрузки не может превышать 2 года")
	}
	return start, end, nil
}

func exportPeriodSlug(startDate, endDate string) string {
	sd, err1 := time.Parse("2006-01-02", startDate)
	ed, err2 := time.Parse("2006-01-02", endDate)
	if err1 == nil && err2 == nil && sd.Year() == ed.Year() && sd.Month() == ed.Month() && sd.Day() == 1 {
		last := time.Date(sd.Year(), sd.Month()+1, 0, 0, 0, 0, 0, time.UTC).Day()
		if ed.Day() == last {
			return sd.Format("2006-01")
		}
	}
	return startDate + "_" + endDate
}

func (s *Service) loadWorksExportBundle(ctx context.Context, userID int64, filter WorksExportFilter) (*worksExportBundle, error) {
	startDate, endDate, err := ResolveExportDateRange(filter.FromDate, filter.ToDate, filter.Month)
	if err != nil {
		return nil, err
	}

	profileLabel := "Все направления"
	singleProfile := false
	var where []string
	var args []any
	where = append(where, "wp.user_id = ?", "we.work_date >= ?", "we.work_date <= ?")
	args = append(args, userID, startDate, endDate)

	if filter.ProfileID != nil && *filter.ProfileID > 0 {
		var name string
		err := s.conn.QueryRowContext(ctx, `SELECT name FROM work_profiles WHERE id = ? AND user_id = ?`, *filter.ProfileID, userID).Scan(&name)
		if errors.Is(err, sql.ErrNoRows) {
			return nil, model.ErrNotFound
		}
		if err != nil {
			return nil, fmt.Errorf("lookup export profile: %w", err)
		}
		profileLabel = name
		singleProfile = true
		where = append(where, "we.profile_id = ?")
		args = append(args, *filter.ProfileID)
	}

	rows, err := s.conn.QueryContext(ctx, fmt.Sprintf(`
		SELECT we.work_date, wp.name, COALESCE(o.title, ''), we.work_type_name,
		       we.object_location, we.quantity, we.unit, we.unit_price_cents, we.total_cents,
		       CASE WHEN we.currency <> '' THEN we.currency ELSE COALESCE(json_extract(ps.payment_rules_json, '$.currency'), 'BYN') END,
		       we.comment, we.is_paid
		FROM work_entries we
		JOIN work_profiles wp ON wp.id = we.profile_id
		LEFT JOIN profile_settings ps ON ps.profile_id = wp.id
		LEFT JOIN orders o ON o.id = we.order_id
		WHERE %s
		ORDER BY we.work_date ASC, we.id ASC
	`, strings.Join(where, " AND ")), args...)
	if err != nil {
		return nil, fmt.Errorf("export works query: %w", err)
	}
	defer rows.Close()

	bundle := &worksExportBundle{
		StartDate:     startDate,
		EndDate:       endDate,
		ProfileLabel:  profileLabel,
		SingleProfile: singleProfile,
		ShowMoney:     filter.ShowMoney,
		GeneratedAt:   time.Now(),
	}

	type groupKey struct {
		name string
		unit string
		cur  string
	}
	gMap := map[groupKey]*exportGroup{}
	var gOrder []groupKey
	cMap := map[string]*exportCurrencySum{}
	var cOrder []string

	for rows.Next() {
		var r worksExportRow
		var paidInt int
		if err := rows.Scan(
			&r.WorkDate, &r.ProfileName, &r.OrderTitle, &r.WorkTypeName,
			&r.ObjectLocation, &r.Quantity, &r.Unit, &r.UnitPriceCents,
			&r.TotalCents, &r.Currency, &r.Comment, &paidInt,
		); err != nil {
			return nil, err
		}
		r.IsPaid = paidInt != 0
		r.Currency = strings.ToUpper(strings.TrimSpace(r.Currency))
		if r.Currency == "" {
			r.Currency = "BYN"
		}
		bundle.Rows = append(bundle.Rows, r)
		bundle.TotalQuantity += r.Quantity

		gk := groupKey{name: r.WorkTypeName, unit: r.Unit}
		if filter.ShowMoney {
			gk.cur = r.Currency
		}
		g, ok := gMap[gk]
		if !ok {
			g = &exportGroup{Name: r.WorkTypeName, Unit: r.Unit, Currency: gk.cur}
			gMap[gk] = g
			gOrder = append(gOrder, gk)
		}
		g.Count++
		g.Quantity += r.Quantity
		g.TotalCents += r.TotalCents

		cs, ok := cMap[r.Currency]
		if !ok {
			cs = &exportCurrencySum{Currency: r.Currency}
			cMap[r.Currency] = cs
			cOrder = append(cOrder, r.Currency)
		}
		cs.TotalCents += r.TotalCents
		if r.IsPaid {
			cs.PaidCents += r.TotalCents
		} else {
			cs.UnpaidCents += r.TotalCents
		}
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate export works: %w", err)
	}
	for _, k := range gOrder {
		bundle.Groups = append(bundle.Groups, *gMap[k])
	}
	for _, c := range cOrder {
		bundle.CurrencySums = append(bundle.CurrencySums, *cMap[c])
	}
	return bundle, nil
}

// ExportCSVRange exports works for a custom date range (or single month) as UTF-8 BOM CSV.
func (s *Service) ExportCSVRange(ctx context.Context, userID int64, fromDate, toDate, yearMonth string, profileID *int64) ([]byte, string, error) {
	bundle, err := s.loadWorksExportBundle(ctx, userID, WorksExportFilter{
		FromDate:  fromDate,
		ToDate:    toDate,
		Month:     yearMonth,
		ProfileID: profileID,
		ShowMoney: true,
	})
	if err != nil {
		return nil, "", err
	}
	var buf bytes.Buffer
	buf.Write([]byte{0xEF, 0xBB, 0xBF})
	w := csv.NewWriter(&buf)
	w.Comma = ';'
	_ = w.Write([]string{"Дата", "Профиль", "Заказ", "Вид работы", "Объект", "Количество", "Ед.", "Тариф", "Сумма", "Валюта", "Комментарий"})
	for _, r := range bundle.Rows {
		_ = w.Write([]string{
			sanitizeCSVCell(r.WorkDate),
			sanitizeCSVCell(r.ProfileName),
			sanitizeCSVCell(r.OrderTitle),
			sanitizeCSVCell(r.WorkTypeName),
			sanitizeCSVCell(r.ObjectLocation),
			fmt.Sprintf("%.2f", r.Quantity),
			sanitizeCSVCell(r.Unit),
			fmt.Sprintf("%.2f", model.CentsToFloat(r.UnitPriceCents)),
			fmt.Sprintf("%.2f", model.CentsToFloat(r.TotalCents)),
			sanitizeCSVCell(r.Currency),
			sanitizeCSVCell(r.Comment),
		})
	}
	w.Flush()
	if err := w.Error(); err != nil {
		return nil, "", err
	}
	return buf.Bytes(), fmt.Sprintf("obol-works-%s.csv", exportPeriodSlug(bundle.StartDate, bundle.EndDate)), nil
}

// ExportReportHTML renders a self-contained, mobile-friendly, printable HTML works report.
func (s *Service) ExportReportHTML(ctx context.Context, userID int64, filter WorksExportFilter) ([]byte, string, error) {
	b, err := s.loadWorksExportBundle(ctx, userID, filter)
	if err != nil {
		return nil, "", err
	}
	var buf bytes.Buffer
	esc := html.EscapeString
	period := formatReportDateRU(b.StartDate) + " — " + formatReportDateRU(b.EndDate)

	buf.WriteString(`<!doctype html><html lang="ru"><head><meta charset="utf-8">`)
	buf.WriteString(`<meta name="viewport" content="width=device-width,initial-scale=1">`)
	buf.WriteString(`<title>Отчёт о работах · ` + esc(period) + `</title><style>`)
	buf.WriteString(reportHTMLStyles)
	buf.WriteString(`</style></head><body><div class="wrap">`)

	buf.WriteString(`<header class="hdr"><div><p class="eyebrow">Obol · Отчёт о выполненных работах</p>`)
	buf.WriteString(`<h1>` + esc(period) + `</h1>`)
	buf.WriteString(`<p class="meta">Направление: <strong>` + esc(b.ProfileLabel) + `</strong> · Сформирован: ` + esc(b.GeneratedAt.Format("02.01.2006 15:04")) + `</p></div>`)
	if b.ShowMoney && len(b.CurrencySums) > 0 {
		buf.WriteString(`<div class="total-box"><span class="lbl">Итого</span>`)
		for _, cs := range b.CurrencySums {
			buf.WriteString(`<div class="total-val">` + esc(formatReportMoney(cs.TotalCents, cs.Currency)) + `</div>`)
		}
		buf.WriteString(`</div>`)
	}
	buf.WriteString(`</header>`)

	// Summary cards
	buf.WriteString(`<section class="cards">`)
	buf.WriteString(fmt.Sprintf(`<div class="card"><span class="lbl">Записей</span><strong>%d</strong></div>`, len(b.Rows)))
	buf.WriteString(`<div class="card"><span class="lbl">Всего единиц</span><strong>` + esc(formatReportQty(b.TotalQuantity)) + `</strong></div>`)
	if b.ShowMoney && len(b.CurrencySums) > 0 {
		var paidParts, unpaidParts []string
		for _, cs := range b.CurrencySums {
			paidParts = append(paidParts, formatReportMoney(cs.PaidCents, cs.Currency))
			unpaidParts = append(unpaidParts, formatReportMoney(cs.UnpaidCents, cs.Currency))
		}
		buf.WriteString(`<div class="card"><span class="lbl">Выплачено</span><strong class="ok">` + esc(strings.Join(paidParts, " · ")) + `</strong></div>`)
		buf.WriteString(`<div class="card"><span class="lbl">Не выплачено</span><strong class="muted">` + esc(strings.Join(unpaidParts, " · ")) + `</strong></div>`)
	}
	buf.WriteString(`</section>`)

	if len(b.Rows) == 0 {
		buf.WriteString(`<section class="panel empty">За выбранный период выполненных работ не найдено.</section>`)
	} else {
		// Summary by work type
		buf.WriteString(`<section class="panel"><h2>По видам работ</h2><table class="tbl"><thead><tr>`)
		buf.WriteString(`<th>Вид работы</th><th class="r">Зап.</th><th class="r">Кол-во</th>`)
		if b.ShowMoney {
			buf.WriteString(`<th class="r">Сумма</th>`)
		}
		buf.WriteString(`</tr></thead><tbody>`)
		for _, g := range b.Groups {
			buf.WriteString(`<tr>`)
			buf.WriteString(`<td data-label="Вид работы">` + esc(g.Name) + `</td>`)
			buf.WriteString(fmt.Sprintf(`<td class="r mono" data-label="Зап.">%d</td>`, g.Count))
			buf.WriteString(`<td class="r mono" data-label="Кол-во">` + esc(formatReportQty(g.Quantity)+" "+g.Unit) + `</td>`)
			if b.ShowMoney {
				buf.WriteString(`<td class="r mono strong" data-label="Сумма">` + esc(formatReportMoney(g.TotalCents, g.Currency)) + `</td>`)
			}
			buf.WriteString(`</tr>`)
		}
		buf.WriteString(`</tbody></table></section>`)

		// Detailed work entries
		buf.WriteString(`<section class="panel"><h2>Выполненные работы</h2><table class="tbl entries"><thead><tr>`)
		buf.WriteString(`<th>Дата</th>`)
		if !b.SingleProfile {
			buf.WriteString(`<th>Направление</th>`)
		}
		buf.WriteString(`<th>Вид работы</th><th class="r">Кол-во</th>`)
		if b.ShowMoney {
			buf.WriteString(`<th class="r">Тариф</th><th class="r">Сумма</th><th>Статус</th>`)
		}
		buf.WriteString(`</tr></thead><tbody>`)
		for _, r := range b.Rows {
			var sub []string
			if r.OrderTitle != "" {
				sub = append(sub, "Заказ: "+r.OrderTitle)
			}
			if r.ObjectLocation != "" {
				sub = append(sub, r.ObjectLocation)
			}
			if r.Comment != "" {
				sub = append(sub, r.Comment)
			}
			buf.WriteString(`<tr>`)
			buf.WriteString(`<td class="mono nw" data-label="Дата">` + esc(formatReportDateRU(r.WorkDate)) + `</td>`)
			if !b.SingleProfile {
				buf.WriteString(`<td data-label="Направление">` + esc(r.ProfileName) + `</td>`)
			}
			buf.WriteString(`<td data-label="Работа"><div class="wname">` + esc(r.WorkTypeName) + `</div>`)
			if len(sub) > 0 {
				buf.WriteString(`<div class="wsub">` + esc(strings.Join(sub, " · ")) + `</div>`)
			}
			buf.WriteString(`</td>`)
			buf.WriteString(`<td class="r mono nw" data-label="Кол-во">` + esc(formatReportQty(r.Quantity)+" "+r.Unit) + `</td>`)
			if b.ShowMoney {
				buf.WriteString(`<td class="r mono nw" data-label="Тариф">` + esc(formatReportMoney(r.UnitPriceCents, r.Currency)) + `</td>`)
				buf.WriteString(`<td class="r mono nw strong" data-label="Сумма">` + esc(formatReportMoney(r.TotalCents, r.Currency)) + `</td>`)
				badge := `<span class="badge">Не выплачено</span>`
				if r.IsPaid {
					badge = `<span class="badge paid">Выплачено</span>`
				}
				buf.WriteString(`<td data-label="Статус">` + badge + `</td>`)
			}
			buf.WriteString(`</tr>`)
		}
		buf.WriteString(`</tbody></table></section>`)
	}

	buf.WriteString(`<footer class="ftr">Сформировано в Obol · Для сохранения в PDF используйте «Поделиться → Печать».</footer>`)
	buf.WriteString(`</div></body></html>`)
	return buf.Bytes(), fmt.Sprintf("obol-works-%s.html", exportPeriodSlug(b.StartDate, b.EndDate)), nil
}

// ExportReportText renders a concise Russian summary suitable for Telegram/WhatsApp/email forwarding.
func (s *Service) ExportReportText(ctx context.Context, userID int64, filter WorksExportFilter) ([]byte, string, error) {
	b, err := s.loadWorksExportBundle(ctx, userID, filter)
	if err != nil {
		return nil, "", err
	}
	var out strings.Builder
	period := formatReportDateRU(b.StartDate) + " — " + formatReportDateRU(b.EndDate)
	fmt.Fprintf(&out, "Отчёт о выполненных работах\nПериод: %s\nНаправление: %s\n", period, b.ProfileLabel)
	if len(b.Rows) == 0 {
		out.WriteString("\nЗа выбранный период записей не найдено.\n")
		return []byte(out.String()), fmt.Sprintf("obol-works-%s.txt", exportPeriodSlug(b.StartDate, b.EndDate)), nil
	}

	lastDate := ""
	for _, r := range b.Rows {
		if r.WorkDate != lastDate {
			lastDate = r.WorkDate
			fmt.Fprintf(&out, "\n%s\n", formatReportDateRU(r.WorkDate))
		}
		prefix := "• "
		if !b.SingleProfile {
			prefix = "• [" + r.ProfileName + "] "
		}
		if b.ShowMoney {
			fmt.Fprintf(&out, "%s%s — %s %s × %s = %s",
				prefix, r.WorkTypeName, formatReportQty(r.Quantity), r.Unit,
				formatReportMoney(r.UnitPriceCents, r.Currency), formatReportMoney(r.TotalCents, r.Currency))
		} else {
			fmt.Fprintf(&out, "%s%s — %s %s", prefix, r.WorkTypeName, formatReportQty(r.Quantity), r.Unit)
		}
		var details []string
		if r.OrderTitle != "" {
			details = append(details, r.OrderTitle)
		}
		if r.ObjectLocation != "" {
			details = append(details, r.ObjectLocation)
		}
		if r.Comment != "" {
			details = append(details, r.Comment)
		}
		if len(details) > 0 {
			fmt.Fprintf(&out, " (%s)", strings.Join(details, ", "))
		}
		out.WriteByte('\n')
	}

	fmt.Fprintf(&out, "\nИтого записей: %d · Единиц: %s", len(b.Rows), formatReportQty(b.TotalQuantity))
	if b.ShowMoney && len(b.CurrencySums) > 0 {
		var parts []string
		for _, cs := range b.CurrencySums {
			parts = append(parts, formatReportMoney(cs.TotalCents, cs.Currency))
		}
		fmt.Fprintf(&out, "\nСумма: %s", strings.Join(parts, " · "))
	}
	out.WriteByte('\n')
	return []byte(out.String()), fmt.Sprintf("obol-works-%s.txt", exportPeriodSlug(b.StartDate, b.EndDate)), nil
}

func formatReportCurrency(code string) string {
	switch strings.ToUpper(strings.TrimSpace(code)) {
	case "", "BYN", "BLR":
		return "BYN"
	default:
		return model.CurrencySymbol(code)
	}
}

func formatReportMoney(cents int64, cur string) string {
	neg := cents < 0
	abs := cents
	if neg {
		abs = -abs
	}
	whole := abs / 100
	frac := abs % 100
	s := strconvFormatGrouped(whole)
	if neg {
		return fmt.Sprintf("-%s,%02d %s", s, frac, formatReportCurrency(cur))
	}
	return fmt.Sprintf("%s,%02d %s", s, frac, formatReportCurrency(cur))
}

func strconvFormatGrouped(n int64) string {
	raw := fmt.Sprintf("%d", n)
	if len(raw) <= 3 {
		return raw
	}
	var b strings.Builder
	rem := len(raw) % 3
	if rem > 0 {
		b.WriteString(raw[:rem])
		b.WriteByte(' ')
	}
	for i := rem; i < len(raw); i += 3 {
		if i > rem {
			b.WriteByte(' ')
		}
		b.WriteString(raw[i : i+3])
	}
	return b.String()
}

func formatReportQty(q float64) string {
	if math.Abs(q-math.Round(q)) < 1e-9 {
		return fmt.Sprintf("%.0f", math.Round(q))
	}
	return strings.TrimRight(strings.TrimRight(fmt.Sprintf("%.2f", q), "0"), ".")
}

func formatReportDateRU(iso string) string {
	if len(iso) < 10 {
		return iso
	}
	return iso[8:10] + "." + iso[5:7] + "." + iso[0:4]
}

const reportHTMLStyles = `
:root{--bg:#f8f5f1;--card:#ffffff;--fg:#221c18;--muted:#6c625a;--line:#e3ddd6;--accent:#a6382e;--sage:#2f6244;--sage-bg:#e6f1ea;--chip:#f0ebe4}
*{box-sizing:border-box}
body{margin:0;padding:16px;background:var(--bg);color:var(--fg);font:14px/1.45 -apple-system,BlinkMacSystemFont,"Segoe UI",Roboto,sans-serif}
.wrap{max-width:980px;margin:0 auto;display:flex;flex-direction:column;gap:14px}
.hdr{background:var(--card);border:1px solid var(--line);border-radius:10px;padding:18px;display:flex;flex-wrap:wrap;justify-content:space-between;align-items:center;gap:12px}
.eyebrow{margin:0 0 4px;font-size:12px;text-transform:uppercase;letter-spacing:.06em;color:var(--accent);font-weight:600}
h1{margin:0;font-size:22px;font-weight:700}
h2{margin:0 0 10px;font-size:15px;font-weight:600}
.meta{margin:6px 0 0;color:var(--muted);font-size:13px}
.total-box{background:var(--chip);border-radius:8px;padding:10px 14px;text-align:right;min-width:160px}
.lbl{display:block;font-size:11px;text-transform:uppercase;letter-spacing:.05em;color:var(--muted)}
.total-val{font-size:20px;font-weight:700;color:var(--accent);font-variant-numeric:tabular-nums}
.cards{display:grid;grid-template-columns:repeat(auto-fit,minmax(140px,1fr));gap:10px}
.card{background:var(--card);border:1px solid var(--line);border-radius:8px;padding:12px}
.card strong{display:block;margin-top:4px;font-size:16px;font-variant-numeric:tabular-nums}
.card .ok{color:var(--sage)}.card .muted{color:var(--muted)}
.panel{background:var(--card);border:1px solid var(--line);border-radius:10px;padding:16px}
.empty{text-align:center;color:var(--muted);padding:28px}
.tbl{width:100%;border-collapse:collapse}
.tbl th,.tbl td{padding:8px 10px;border-bottom:1px solid var(--line);text-align:left;vertical-align:top}
.tbl th{font-size:11px;text-transform:uppercase;letter-spacing:.04em;color:var(--muted);background:#faf8f5}
.tbl tr:last-child td{border-bottom:none}
.r{text-align:right}.mono{font-variant-numeric:tabular-nums}.nw{white-space:nowrap}.strong{font-weight:600}
.wname{font-weight:500}.wsub{font-size:12px;color:var(--muted);margin-top:2px}
.badge{display:inline-block;padding:2px 8px;border-radius:999px;font-size:11px;background:var(--chip);color:var(--muted);white-space:nowrap}
.badge.paid{background:var(--sage-bg);color:var(--sage)}
.ftr{text-align:center;color:var(--muted);font-size:12px;padding:4px 0 12px}
@media(max-width:640px){
  body{padding:10px}
  .total-box{width:100%;text-align:left}
  .tbl thead{display:none}
  .tbl,.tbl tbody,.tbl tr,.tbl td{display:block;width:100%}
  .tbl tr{border:1px solid var(--line);border-radius:8px;margin-bottom:8px;padding:8px 10px;background:#fff}
  .tbl tr:last-child{margin-bottom:0}
  .tbl td{border:none;padding:3px 0;display:flex;justify-content:space-between;gap:12px;text-align:right}
  .tbl td::before{content:attr(data-label);font-size:11px;color:var(--muted);text-transform:uppercase;letter-spacing:.03em;text-align:left;flex-shrink:0}
  .tbl td[data-label="Работа"]{flex-direction:column;text-align:left;gap:2px}
  .tbl td[data-label="Вид работы"]{text-align:left;flex-direction:column;gap:2px}
  .wsub{text-align:left}
}
@media print{
  body{background:#fff;padding:0}
  .hdr,.card,.panel{border-color:#ccc;break-inside:avoid}
  .ftr{display:none}
}
`
