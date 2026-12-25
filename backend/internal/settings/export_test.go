package settings

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"github.com/avpdev/obol/internal/db"
	"github.com/avpdev/obol/internal/model"
)

func TestWorksReportExportsRangeEscapingAndIsolation(t *testing.T) {
	conn, err := db.Open(filepath.Join(t.TempDir(), "export.sqlite"))
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer conn.Close()

	resU1, err := conn.Exec(`INSERT INTO users (username, password_hash) VALUES ('u1', 'x')`)
	if err != nil {
		t.Fatalf("insert u1: %v", err)
	}
	u1, _ := resU1.LastInsertId()
	resU2, err := conn.Exec(`INSERT INTO users (username, password_hash) VALUES ('u2', 'x')`)
	if err != nil {
		t.Fatalf("insert u2: %v", err)
	}
	u2, _ := resU2.LastInsertId()

	resP1, _ := conn.Exec(`INSERT INTO work_profiles (user_id, name) VALUES (?, 'Монтаж')`, u1)
	p1, _ := resP1.LastInsertId()
	resP2, _ := conn.Exec(`INSERT INTO work_profiles (user_id, name) VALUES (?, 'Чужой профиль')`, u2)
	p2, _ := resP2.LastInsertId()

	_, err = conn.Exec(`
		INSERT INTO work_entries (profile_id, work_date, work_type_name, object_location, quantity, unit, unit_price_cents, total_cents, currency, comment, is_paid)
		VALUES
		(?, '2026-12-01', 'Монтаж <script>alert(1)</script>', 'Склад №1', 2, 'шт', 5000, 10000, 'BYN', 'Коммент', 1),
		(?, '2026-12-15', 'Протяжка кабеля', 'Офис', 10.5, 'м', 200, 2100, 'USD', '', 0),
		(?, '2026-11-30', 'Ноябрьская работа', '', 1, 'шт', 3000, 3000, 'BYN', '', 0),
		(?, '2026-12-05', 'Секретная работа u2', '', 1, 'шт', 9900, 9900, 'BYN', '', 0)
	`, p1, p1, p1, p2)
	if err != nil {
		t.Fatalf("seed work_entries: %v", err)
	}

	svc := NewService(conn, "")
	ctx := context.Background()

	// Full December HTML report: escapes XSS, separates currencies, excludes Nov & user2.
	htmlBytes, htmlName, err := svc.ExportReportHTML(ctx, u1, WorksExportFilter{
		FromDate:  "2026-12-01",
		ToDate:    "2026-12-31",
		ProfileID: &p1,
		ShowMoney: true,
	})
	if err != nil {
		t.Fatalf("ExportReportHTML: %v", err)
	}
	if htmlName != "obol-works-2026-12.html" {
		t.Fatalf("unexpected filename: %s", htmlName)
	}
	htmlStr := string(htmlBytes)
	if strings.Contains(htmlStr, "<script>alert(1)</script>") {
		t.Fatalf("raw script tag leaked into HTML report")
	}
	if !strings.Contains(htmlStr, "&lt;script&gt;alert(1)&lt;/script&gt;") {
		t.Fatalf("escaped work name missing from HTML report")
	}
	if strings.Contains(htmlStr, "Ноябрьская работа") || strings.Contains(htmlStr, "Секретная работа u2") {
		t.Fatalf("out-of-range or foreign user row leaked into HTML report")
	}
	if !strings.Contains(htmlStr, "100,00 BYN") || !strings.Contains(htmlStr, "21,00 $") {
		t.Fatalf("currency totals missing in HTML report")
	}

	// Custom sub-range plain text with show_money=false.
	txtBytes, txtName, err := svc.ExportReportText(ctx, u1, WorksExportFilter{
		FromDate:  "2026-12-01",
		ToDate:    "2026-12-10",
		ProfileID: &p1,
		ShowMoney: false,
	})
	if err != nil {
		t.Fatalf("ExportReportText: %v", err)
	}
	if txtName != "obol-works-2026-12-01_2026-12-10.txt" {
		t.Fatalf("unexpected txt filename: %s", txtName)
	}
	txt := string(txtBytes)
	if strings.Contains(txt, "100,00 BYN") || strings.Contains(txt, "Протяжка кабеля") {
		t.Fatalf("money or out-of-range entry leaked into text report: %s", txt)
	}
	if !strings.Contains(txt, "01.12.2026") || !strings.Contains(txt, "2 шт") {
		t.Fatalf("expected date/qty missing in text report: %s", txt)
	}

	// CSV custom range.
	csvBytes, csvName, err := svc.ExportCSVRange(ctx, u1, "2026-12-10", "2026-12-20", "", &p1)
	if err != nil {
		t.Fatalf("ExportCSVRange: %v", err)
	}
	if csvName != "obol-works-2026-12-10_2026-12-20.csv" {
		t.Fatalf("unexpected csv filename: %s", csvName)
	}
	csvStr := string(csvBytes)
	if !strings.Contains(csvStr, "Протяжка кабеля") || strings.Contains(csvStr, "Склад №1") {
		t.Fatalf("unexpected csv range output: %s", csvStr)
	}

	// Cross-user profile access rejected.
	if _, _, err := svc.ExportReportHTML(ctx, u1, WorksExportFilter{
		FromDate:  "2026-12-01",
		ToDate:    "2026-12-31",
		ProfileID: &p2,
	}); !errors.Is(err, model.ErrNotFound) {
		t.Fatalf("expected ErrNotFound for foreign profile, got %v", err)
	}

	// Invalid range rejected.
	if _, _, err := ResolveExportDateRange("2026-12-31", "2026-12-01", ""); !errors.Is(err, model.ErrValidation) {
		t.Fatalf("expected validation error for inverted range, got %v", err)
	}
	if _, _, err := ResolveExportDateRange("2026-12-01", "", ""); !errors.Is(err, model.ErrValidation) {
		t.Fatalf("expected validation error for partial range, got %v", err)
	}
}
