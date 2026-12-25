package httpapi_test

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/avpdev/obol/internal/accruals"
	"github.com/avpdev/obol/internal/analytics"
	"github.com/avpdev/obol/internal/auth"
	"github.com/avpdev/obol/internal/catalog"
	"github.com/avpdev/obol/internal/db"
	"github.com/avpdev/obol/internal/httpapi"
	"github.com/avpdev/obol/internal/orders"
	"github.com/avpdev/obol/internal/profiles"
	"github.com/avpdev/obol/internal/settings"
	"github.com/avpdev/obol/internal/timesheet"
)

type testEnv struct {
	ts   *httptest.Server
	conn *sql.DB
}

func newTestEnv(t *testing.T) *testEnv {
	t.Helper()
	dbPath := filepath.Join(t.TempDir(), "obol-test.sqlite")
	conn, err := db.Open(dbPath)
	if err != nil {
		t.Fatalf("open test db: %v", err)
	}
	t.Cleanup(func() { _ = conn.Close() })

	authSvc := auth.NewService(conn)
	profilesSvc := profiles.NewService(conn)
	catalogSvc := catalog.NewService(conn, profilesSvc)
	ordersSvc := orders.NewService(conn, profilesSvc)
	accrualsSvc := accruals.NewService(conn, profilesSvc)
	timesheetSvc := timesheet.NewService(conn, profilesSvc, accrualsSvc)
	analyticsSvc := analytics.NewService(conn, profilesSvc, accrualsSvc)
	settingsSvc := settings.NewService(conn, dbPath)

	srv := httpapi.NewServer(
		context.Background(),
		conn,
		authSvc,
		profilesSvc,
		catalogSvc,
		ordersSvc,
		timesheetSvc,
		accrualsSvc,
		analyticsSvc,
		settingsSvc,
		nil,
		nil,
	)

	ts := httptest.NewServer(srv.Handler())
	t.Cleanup(ts.Close)
	return &testEnv{ts: ts, conn: conn}
}

func doReq(t *testing.T, client *http.Client, method, url string, body any, cookies []*http.Cookie) (*http.Response, []byte) {
	t.Helper()
	var r io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			t.Fatalf("marshal body: %v", err)
		}
		r = bytes.NewReader(b)
	}
	req, err := http.NewRequest(method, url, r)
	if err != nil {
		t.Fatalf("new request: %v", err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	for _, c := range cookies {
		req.AddCookie(c)
	}
	resp, err := client.Do(req)
	if err != nil {
		t.Fatalf("do request %s %s: %v", method, url, err)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read response: %v", err)
	}
	return resp, raw
}

func setupAndLogin(t *testing.T, env *testEnv) (*http.Client, []*http.Cookie) {
	t.Helper()
	client := env.ts.Client()
	resp, raw := doReq(t, client, http.MethodPost, env.ts.URL+"/api/auth/setup", map[string]any{
		"username":  "owner",
		"password":  "secret123",
		"seed_demo": false,
	}, nil)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("setup expected 201, got %d: %s", resp.StatusCode, raw)
	}
	return client, resp.Cookies()
}

func TestAuthFailClosedAndSetupConflict(t *testing.T) {
	env := newTestEnv(t)
	client := env.ts.Client()

	// Unauthenticated access must fail closed with 401.
	resp, _ := doReq(t, client, http.MethodGet, env.ts.URL+"/api/profiles", nil, nil)
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 for unauthenticated /api/profiles, got %d", resp.StatusCode)
	}

	// Setup succeeds once.
	_, cookies := setupAndLogin(t, env)

	// Second setup must be rejected with 409 Conflict.
	resp, _ = doReq(t, client, http.MethodPost, env.ts.URL+"/api/auth/setup", map[string]any{
		"username": "attacker",
		"password": "password123",
	}, nil)
	if resp.StatusCode != http.StatusConflict {
		t.Fatalf("expected 409 on duplicate setup, got %d", resp.StatusCode)
	}

	// Wrong login password returns 401.
	resp, _ = doReq(t, client, http.MethodPost, env.ts.URL+"/api/auth/login", map[string]any{
		"username": "owner",
		"password": "wrong-password",
	}, nil)
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 on wrong password, got %d", resp.StatusCode)
	}

	// Secret masking check on settings.
	resp, raw := doReq(t, client, http.MethodPatch, env.ts.URL+"/api/settings", map[string]any{
		"telegram_bot_token": "999999:TESTTOKENVALUE1234",
	}, cookies)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 updating settings, got %d: %s", resp.StatusCode, raw)
	}
	if strings.Contains(string(raw), "TESTTOKENVALUE1234") {
		t.Fatalf("telegram bot token leaked unmasked in response: %s", raw)
	}
	if !strings.Contains(string(raw), "***...1234") {
		t.Fatalf("expected masked token ***...1234, got: %s", raw)
	}
}

func TestProfileIsolationAndTariffSnapshotImmutability(t *testing.T) {
	env := newTestEnv(t)
	client, cookies := setupAndLogin(t, env)

	createProf := func(name string) int64 {
		resp, raw := doReq(t, client, http.MethodPost, env.ts.URL+"/api/profiles", map[string]any{"name": name}, cookies)
		if resp.StatusCode != http.StatusCreated {
			t.Fatalf("create profile %s: %d %s", name, resp.StatusCode, raw)
		}
		var p struct {
			ID int64 `json:"id"`
		}
		_ = json.Unmarshal(raw, &p)
		return p.ID
	}

	profA := createProf("Монтажные работы")
	profB := createProf("IT-разработка")

	// Create work type in Profile A at 85.00.
	resp, raw := doReq(t, client, http.MethodPost, env.ts.URL+"/api/work-types", map[string]any{
		"profile_id": profA,
		"name":       "Монтаж щита",
		"unit":       "шт",
		"unit_price": 85.00,
	}, cookies)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create work type: %d %s", resp.StatusCode, raw)
	}
	var wtA struct {
		ID int64 `json:"id"`
	}
	_ = json.Unmarshal(raw, &wtA)

	// Create order in Profile B.
	resp, raw = doReq(t, client, http.MethodPost, env.ts.URL+"/api/orders", map[string]any{
		"profile_id": profB,
		"title":      "Order in B",
		"price":      500.00,
	}, cookies)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create order: %d %s", resp.StatusCode, raw)
	}
	var ordDetail struct {
		Order struct {
			ID int64 `json:"id"`
		} `json:"order"`
	}
	_ = json.Unmarshal(raw, &ordDetail)

	// Cross-profile invariant: linking Profile A's work entry to Profile B's order MUST fail with 400.
	resp, _ = doReq(t, client, http.MethodPost, env.ts.URL+"/api/work-entries", map[string]any{
		"profile_id":   profA,
		"work_type_id": wtA.ID,
		"order_id":     ordDetail.Order.ID,
		"work_date":    "2026-12-10",
		"quantity":     2,
	}, cookies)
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400 on cross-profile order link, got %d", resp.StatusCode)
	}

	// Create valid work entry in Profile A (without order): 2 * 85.00 = 170.00.
	resp, raw = doReq(t, client, http.MethodPost, env.ts.URL+"/api/work-entries", map[string]any{
		"profile_id":   profA,
		"work_type_id": wtA.ID,
		"work_date":    "2026-12-10",
		"quantity":     2,
	}, cookies)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create work entry: %d %s", resp.StatusCode, raw)
	}
	var entry struct {
		ID        int64   `json:"id"`
		UnitPrice float64 `json:"unit_price"`
		Total     float64 `json:"total"`
	}
	_ = json.Unmarshal(raw, &entry)
	if entry.Total != 170.0 {
		t.Fatalf("expected total 170.0, got %v", entry.Total)
	}

	// Update tariff to 120.00 and deactivate work type.
	resp, _ = doReq(t, client, http.MethodPut, fmt.Sprintf("%s/api/work-types/%d", env.ts.URL, wtA.ID), map[string]any{
		"unit_price": 120.00,
		"is_active":  false,
	}, cookies)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("update work type failed: %d", resp.StatusCode)
	}

	// Inactive work type must be rejected for new entries.
	resp, _ = doReq(t, client, http.MethodPost, env.ts.URL+"/api/work-entries", map[string]any{
		"profile_id":   profA,
		"work_type_id": wtA.ID,
		"work_date":    "2026-12-11",
		"quantity":     1,
	}, cookies)
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400 for inactive work type, got %d", resp.StatusCode)
	}

	// Historical entry must retain original 85.00 rate and 170.00 total.
	resp, raw = doReq(t, client, http.MethodGet, fmt.Sprintf("%s/api/work-entries?month=2026-12&profile_id=%d", env.ts.URL, profA), nil, cookies)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("list entries failed: %d", resp.StatusCode)
	}
	var hist struct {
		TotalAmount float64 `json:"total_amount"`
		Entries     []struct {
			UnitPrice float64 `json:"unit_price"`
			Total     float64 `json:"total"`
		} `json:"entries"`
	}
	_ = json.Unmarshal(raw, &hist)
	if len(hist.Entries) != 1 || hist.Entries[0].UnitPrice != 85.0 || hist.TotalAmount != 170.0 {
		t.Fatalf("tariff immutability violated: %s", raw)
	}

	// Profile isolation check: Profile B work-entries must be empty.
	resp, raw = doReq(t, client, http.MethodGet, fmt.Sprintf("%s/api/work-entries?month=2026-12&profile_id=%d", env.ts.URL, profB), nil, cookies)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("list entries B failed: %d", resp.StatusCode)
	}
	_ = json.Unmarshal(raw, &hist)
	if len(hist.Entries) != 0 || hist.TotalAmount != 0 {
		t.Fatalf("profile isolation violated for B: %s", raw)
	}
}

func TestFinancialFormulaCalendarBoundsAndBackup(t *testing.T) {
	env := newTestEnv(t)
	client, cookies := setupAndLogin(t, env)

	// Create profile with auto salary 500.00.
	resp, raw := doReq(t, client, http.MethodPost, env.ts.URL+"/api/profiles", map[string]any{"name": "Основной"}, cookies)
	var prof struct {
		ID int64 `json:"id"`
	}
	_ = json.Unmarshal(raw, &prof)

	resp, _ = doReq(t, client, http.MethodPut, env.ts.URL+"/api/salary/settings", map[string]any{
		"profile_id":  prof.ID,
		"base_salary": 500.00,
		"auto_accrue": true,
	}, cookies)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("salary setting failed: %d", resp.StatusCode)
	}

	// Create order worth 9999.00 — MUST NOT be included in earnings!
	resp, raw = doReq(t, client, http.MethodPost, env.ts.URL+"/api/orders", map[string]any{
		"profile_id": prof.ID,
		"title":      "Крупный заказ",
		"price":      9999.00,
		"deadline":   "2020-01-01",
		"status":     "in_progress",
	}, cookies)
	var ordDetail struct {
		Order struct {
			ID        int64 `json:"id"`
			IsOverdue bool  `json:"is_overdue"`
		} `json:"order"`
	}
	_ = json.Unmarshal(raw, &ordDetail)
	if !ordDetail.Order.IsOverdue {
		t.Fatalf("expected order with 2020-01-01 deadline to be overdue")
	}

	// Update order status -> verify history record created.
	resp, raw = doReq(t, client, http.MethodPatch, fmt.Sprintf("%s/api/orders/%d/status", env.ts.URL, ordDetail.Order.ID), map[string]any{
		"status":  "pending",
		"comment": "Ждём клиента",
	}, cookies)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status update failed: %d %s", resp.StatusCode, raw)
	}
	var updatedOrd struct {
		History []struct {
			ToStatus string `json:"to_status"`
		} `json:"history"`
	}
	_ = json.Unmarshal(raw, &updatedOrd)
	if len(updatedOrd.History) < 2 || updatedOrd.History[0].ToStatus != "pending" {
		t.Fatalf("expected order status history entry, got: %s", raw)
	}

	// Create work type and log entries in Nov, Dec, Jan.
	resp, raw = doReq(t, client, http.MethodPost, env.ts.URL+"/api/work-types", map[string]any{
		"profile_id": prof.ID,
		"name":       "Час работы",
		"unit":       "ч",
		"unit_price": 50.00,
	}, cookies)
	var wt struct {
		ID int64 `json:"id"`
	}
	_ = json.Unmarshal(raw, &wt)

	for _, d := range []struct {
		date string
		qty  float64
	}{
		{"2026-11-30", 10}, // outside Dec
		{"2026-12-01", 2},  // 100.00
		{"2026-12-31", 3},  // 150.00
		{"2027-01-01", 10}, // outside Dec
	} {
		resp, _ = doReq(t, client, http.MethodPost, env.ts.URL+"/api/work-entries", map[string]any{
			"profile_id":   prof.ID,
			"work_type_id": wt.ID,
			"work_date":    d.date,
			"quantity":     d.qty,
		}, cookies)
		if resp.StatusCode != http.StatusCreated {
			t.Fatalf("create entry %s failed: %d", d.date, resp.StatusCode)
		}
	}

	// Add bonus 125.00 in 2026-12.
	resp, _ = doReq(t, client, http.MethodPost, env.ts.URL+"/api/accruals", map[string]any{
		"profile_id":   prof.ID,
		"year_month":   "2026-12",
		"accrual_type": "bonus",
		"title":        "Премия",
		"amount":       125.00,
		"accrual_date": "2026-12-15",
	}, cookies)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create accrual failed: %d", resp.StatusCode)
	}

	// Verify Dec dashboard: Works=250 + Salary=500 + Accruals=125 => Total=875 (Order price 9999 excluded!).
	resp, raw = doReq(t, client, http.MethodGet, env.ts.URL+"/api/analytics/dashboard?month=2026-12&date=2026-12-31", nil, cookies)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("dashboard failed: %d %s", resp.StatusCode, raw)
	}
	var dash struct {
		Totals struct {
			Works    float64 `json:"works"`
			Salary   float64 `json:"salary"`
			Accruals float64 `json:"accruals"`
			Total    float64 `json:"total"`
		} `json:"totals"`
		SelectedDay struct {
			Amount float64 `json:"amount"`
		} `json:"selected_day"`
	}
	_ = json.Unmarshal(raw, &dash)
	if dash.Totals.Works != 250 || dash.Totals.Salary != 500 || dash.Totals.Accruals != 125 || dash.Totals.Total != 875 {
		t.Fatalf("unexpected Dec totals: %+v", dash.Totals)
	}
	if dash.SelectedDay.Amount != 150 {
		t.Fatalf("expected 2026-12-31 day KPI 150, got %v", dash.SelectedDay.Amount)
	}

	// Manual override of Dec salary to 600 -> Total becomes 975.
	resp, _ = doReq(t, client, http.MethodPut, env.ts.URL+"/api/salary/override", map[string]any{
		"profile_id": prof.ID,
		"year_month": "2026-12",
		"amount":     600.00,
	}, cookies)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("salary override failed: %d", resp.StatusCode)
	}
	resp, raw = doReq(t, client, http.MethodGet, env.ts.URL+"/api/analytics/dashboard?month=2026-12&date=2026-12-31", nil, cookies)
	_ = json.Unmarshal(raw, &dash)
	if dash.Totals.Salary != 600 || dash.Totals.Total != 975 {
		t.Fatalf("expected overridden salary 600 and total 975, got %+v", dash.Totals)
	}

	// Verify CSV export.
	resp, raw = doReq(t, client, http.MethodGet, env.ts.URL+"/api/export/csv?month=2026-12", nil, cookies)
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(raw), "2026-12-01") || strings.Contains(string(raw), "2026-11-30") {
		t.Fatalf("unexpected CSV export: status=%d body=%s", resp.StatusCode, string(raw))
	}

	// Verify range CSV export and mobile-friendly HTML/text report endpoints.
	resp, raw = doReq(t, client, http.MethodGet, env.ts.URL+"/api/export/csv?from=2026-12-01&to=2026-12-31", nil, cookies)
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(raw), "2026-12-01") {
		t.Fatalf("unexpected range CSV export: status=%d body=%s", resp.StatusCode, string(raw))
	}
	resp, raw = doReq(t, client, http.MethodGet, env.ts.URL+"/api/export/report?from=2026-12-01&to=2026-12-31&format=html&inline=true", nil, cookies)
	if resp.StatusCode != http.StatusOK || !strings.Contains(resp.Header.Get("Content-Type"), "text/html") || !strings.Contains(resp.Header.Get("Content-Security-Policy"), "default-src 'none'") {
		t.Fatalf("unexpected HTML report export: status=%d ct=%q csp=%q", resp.StatusCode, resp.Header.Get("Content-Type"), resp.Header.Get("Content-Security-Policy"))
	}
	if !strings.Contains(string(raw), "01.12.2026") {
		t.Fatalf("HTML report missing expected date: %s", string(raw))
	}
	resp, raw = doReq(t, client, http.MethodGet, env.ts.URL+"/api/export/report?from=2026-12-01&to=2026-12-31&format=text&show_money=false", nil, cookies)
	if resp.StatusCode != http.StatusOK || !strings.Contains(resp.Header.Get("Content-Type"), "text/plain") || !strings.Contains(string(raw), "01.12.2026") {
		t.Fatalf("unexpected text report export: status=%d ct=%q body=%s", resp.StatusCode, resp.Header.Get("Content-Type"), string(raw))
	}
	resp, _ = doReq(t, client, http.MethodGet, env.ts.URL+"/api/export/report?from=2026-12-01&to=2026-12-31&format=exe", nil, cookies)
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400 for invalid report format, got %d", resp.StatusCode)
	}

	// Verify SQLite hot backup returns valid SQLite header and queryable DB.
	resp, raw = doReq(t, client, http.MethodGet, env.ts.URL+"/api/backup/sqlite", nil, cookies)
	if resp.StatusCode != http.StatusOK || !strings.HasPrefix(string(raw), "SQLite format 3") {
		t.Fatalf("invalid SQLite backup response: status=%d len=%d", resp.StatusCode, len(raw))
	}
	backupFile := filepath.Join(t.TempDir(), "restored.sqlite")
	if err := os.WriteFile(backupFile, raw, 0o600); err != nil {
		t.Fatalf("write backup file: %v", err)
	}
	restoredDB, err := db.Open(backupFile)
	if err != nil {
		t.Fatalf("open restored backup sqlite: %v", err)
	}
	defer restoredDB.Close()
	var cnt int
	if err := restoredDB.QueryRow(`SELECT COUNT(1) FROM work_entries`).Scan(&cnt); err != nil || cnt != 4 {
		t.Fatalf("expected 4 work entries in backup db, got cnt=%d err=%v", cnt, err)
	}
}

func TestSetupWithDemoSeedAndAccrualsOverview(t *testing.T) {
	env := newTestEnv(t)
	client := env.ts.Client()

	resp, raw := doReq(t, client, http.MethodPost, env.ts.URL+"/api/auth/setup", map[string]any{
		"username":  "demo",
		"password":  "secret123",
		"seed_demo": true,
	}, nil)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("demo setup failed: %d %s", resp.StatusCode, raw)
	}
	cookies := resp.Cookies()

	resp, raw = doReq(t, client, http.MethodGet, env.ts.URL+"/api/profiles", nil, cookies)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("list demo profiles failed: %d", resp.StatusCode)
	}
	var profs []struct {
		ID   int64  `json:"id"`
		Name string `json:"name"`
	}
	_ = json.Unmarshal(raw, &profs)
	if len(profs) != 3 {
		t.Fatalf("expected 3 demo profiles, got %d", len(profs))
	}

	resp, raw = doReq(t, client, http.MethodGet, env.ts.URL+"/api/analytics/dashboard", nil, cookies)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("demo dashboard failed: %d %s", resp.StatusCode, raw)
	}
	resp, raw = doReq(t, client, http.MethodGet, env.ts.URL+"/api/accruals", nil, cookies)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("demo accruals failed: %d %s", resp.StatusCode, raw)
	}
}

func TestEmptyStateJSONArraysNeverNull(t *testing.T) {
	env := newTestEnv(t)
	client, cookies := setupAndLogin(t, env)

	for _, endpoint := range []string{
		"/api/profiles",
		"/api/orders",
		"/api/work-entries",
		"/api/accruals",
		"/api/analytics/dashboard",
	} {
		resp, raw := doReq(t, client, http.MethodGet, env.ts.URL+endpoint, nil, cookies)
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("%s failed: %d %s", endpoint, resp.StatusCode, raw)
		}
		if strings.Contains(string(raw), ":null") {
			t.Fatalf("endpoint %s returned null array/field in JSON: %s", endpoint, raw)
		}
	}
}

func TestClosedMonthLockPaidTrackingAndMultiCurrency(t *testing.T) {
	env := newTestEnv(t)
	client, cookies := setupAndLogin(t, env)

	// Profile 1 in BYN, Profile 2 in USD.
	resp, raw := doReq(t, client, http.MethodPost, env.ts.URL+"/api/profiles", map[string]any{
		"name": "Монтаж",
		"settings": map[string]any{
			"payment_rules": map[string]any{"currency": "BYN", "has_fixed_salary": false, "rate_mode": "mixed"},
		},
	}, cookies)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create p1: %d %s", resp.StatusCode, raw)
	}
	var p1 struct {
		ID int64 `json:"id"`
	}
	_ = json.Unmarshal(raw, &p1)

	resp, raw = doReq(t, client, http.MethodPost, env.ts.URL+"/api/profiles", map[string]any{
		"name": "IT USD",
		"settings": map[string]any{
			"payment_rules": map[string]any{"currency": "USD", "has_fixed_salary": false, "rate_mode": "hourly"},
		},
	}, cookies)
	var p2 struct {
		ID int64 `json:"id"`
	}
	_ = json.Unmarshal(raw, &p2)

	resp, raw = doReq(t, client, http.MethodPost, env.ts.URL+"/api/work-types", map[string]any{
		"profile_id": p1.ID, "name": "Работа BYN", "unit": "шт", "unit_price": 100.0,
	}, cookies)
	var wt1 struct {
		ID int64 `json:"id"`
	}
	_ = json.Unmarshal(raw, &wt1)

	resp, raw = doReq(t, client, http.MethodPost, env.ts.URL+"/api/work-types", map[string]any{
		"profile_id": p2.ID, "name": "Код USD", "unit": "ч", "unit_price": 40.0,
	}, cookies)
	var wt2 struct {
		ID int64 `json:"id"`
	}
	_ = json.Unmarshal(raw, &wt2)

	resp, raw = doReq(t, client, http.MethodPost, env.ts.URL+"/api/work-entries", map[string]any{
		"profile_id": p1.ID, "work_type_id": wt1.ID, "work_date": "2026-12-05", "quantity": 2,
	}, cookies)
	var entry1 struct {
		ID int64 `json:"id"`
	}
	_ = json.Unmarshal(raw, &entry1)

	_, _ = doReq(t, client, http.MethodPost, env.ts.URL+"/api/work-entries", map[string]any{
		"profile_id": p2.ID, "work_type_id": wt2.ID, "work_date": "2026-12-05", "quantity": 3,
	}, cookies)

	// Mark entry1 as paid and verify dashboard paid_works & mixed_currencies.
	resp, _ = doReq(t, client, http.MethodPatch, fmt.Sprintf("%s/api/work-entries/%d/paid", env.ts.URL, entry1.ID), map[string]any{"is_paid": true}, cookies)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("set work entry paid failed: %d", resp.StatusCode)
	}

	resp, raw = doReq(t, client, http.MethodGet, env.ts.URL+"/api/analytics/dashboard?month=2026-12&date=2026-12-05", nil, cookies)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("dashboard failed: %d %s", resp.StatusCode, raw)
	}
	var dash struct {
		MixedCurrencies bool `json:"mixed_currencies"`
		CurrencyTotals  []struct {
			Currency string  `json:"currency"`
			Total    float64 `json:"total"`
		} `json:"currency_totals"`
		Totals struct {
			PaidWorks   float64 `json:"paid_works"`
			UnpaidWorks float64 `json:"unpaid_works"`
		} `json:"totals"`
	}
	_ = json.Unmarshal(raw, &dash)
	if !dash.MixedCurrencies || len(dash.CurrencyTotals) != 2 {
		t.Fatalf("expected mixed_currencies=true with 2 currency subtotals, got %s", raw)
	}
	if dash.Totals.PaidWorks != 200 || dash.Totals.UnpaidWorks != 120 {
		t.Fatalf("unexpected paid/unpaid breakdown: %+v", dash.Totals)
	}

	// Close 2026-12 for profile 1; creating or deleting work entries for p1 in 2026-12 must fail with 409.
	resp, _ = doReq(t, client, http.MethodPost, env.ts.URL+"/api/periods/close", map[string]any{
		"profile_id": p1.ID, "year_month": "2026-12", "note": "Сверено",
	}, cookies)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("close month failed: %d", resp.StatusCode)
	}
	resp, _ = doReq(t, client, http.MethodPost, env.ts.URL+"/api/work-entries", map[string]any{
		"profile_id": p1.ID, "work_type_id": wt1.ID, "work_date": "2026-12-06", "quantity": 1,
	}, cookies)
	if resp.StatusCode != http.StatusConflict {
		t.Fatalf("expected 409 when adding entry to closed month, got %d", resp.StatusCode)
	}
	// Profile 2 remains open (profile isolation!).
	resp, _ = doReq(t, client, http.MethodPost, env.ts.URL+"/api/work-entries", map[string]any{
		"profile_id": p2.ID, "work_type_id": wt2.ID, "work_date": "2026-12-06", "quantity": 1,
	}, cookies)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("expected p2 to remain open while p1 is closed, got %d", resp.StatusCode)
	}

	// Reopen p1 and verify writes work again.
	resp, _ = doReq(t, client, http.MethodDelete, fmt.Sprintf("%s/api/periods/close?profile_id=%d&month=2026-12", env.ts.URL, p1.ID), nil, cookies)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("reopen failed: %d", resp.StatusCode)
	}
	resp, _ = doReq(t, client, http.MethodPost, env.ts.URL+"/api/work-entries", map[string]any{
		"profile_id": p1.ID, "work_type_id": wt1.ID, "work_date": "2026-12-06", "quantity": 1,
	}, cookies)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("expected 201 after reopen, got %d", resp.StatusCode)
	}
}

func TestAutoBackupAndOrderClientSortFilters(t *testing.T) {
	env := newTestEnv(t)
	client, cookies := setupAndLogin(t, env)

	resp, raw := doReq(t, client, http.MethodPost, env.ts.URL+"/api/profiles", map[string]any{"name": "P1"}, cookies)
	var prof struct {
		ID int64 `json:"id"`
	}
	_ = json.Unmarshal(raw, &prof)

	_, _ = doReq(t, client, http.MethodPost, env.ts.URL+"/api/orders", map[string]any{
		"profile_id": prof.ID, "title": "Alpha", "client_name": "ClientA", "status": "in_progress",
	}, cookies)
	_, _ = doReq(t, client, http.MethodPost, env.ts.URL+"/api/orders", map[string]any{
		"profile_id": prof.ID, "title": "Beta", "client_name": "ClientB", "status": "new",
	}, cookies)

	resp, raw = doReq(t, client, http.MethodGet, fmt.Sprintf("%s/api/orders?profile_id=%d&client=ClientA&sort=newest", env.ts.URL, prof.ID), nil, cookies)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("filter orders by client failed: %d", resp.StatusCode)
	}
	var filtered []struct {
		Title string `json:"title"`
	}
	_ = json.Unmarshal(raw, &filtered)
	if len(filtered) != 1 || filtered[0].Title != "Alpha" {
		t.Fatalf("expected 1 order Alpha, got %s", raw)
	}

	resp, raw = doReq(t, client, http.MethodPost, env.ts.URL+"/api/backups/run", nil, cookies)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("run backup failed: %d %s", resp.StatusCode, raw)
	}
	var backups []struct {
		Name string `json:"name"`
	}
	_ = json.Unmarshal(raw, &backups)
	if len(backups) != 1 || !strings.HasPrefix(backups[0].Name, "obol-auto-") {
		t.Fatalf("expected 1 auto backup entry, got %s", raw)
	}
}

func TestAdHocWorkEntriesAndAllProfilesCatalog(t *testing.T) {
	env := newTestEnv(t)
	client, cookies := setupAndLogin(t, env)

	_, raw := doReq(t, client, http.MethodPost, env.ts.URL+"/api/profiles", map[string]any{"name": "Монтаж"}, cookies)
	var p1 struct {
		ID int64 `json:"id"`
	}
	_ = json.Unmarshal(raw, &p1)

	_, raw = doReq(t, client, http.MethodPost, env.ts.URL+"/api/profiles", map[string]any{"name": "IT"}, cookies)
	var p2 struct {
		ID int64 `json:"id"`
	}
	_ = json.Unmarshal(raw, &p2)

	// Add one catalog item in P2.
	resp, _ := doReq(t, client, http.MethodPost, env.ts.URL+"/api/work-types", map[string]any{
		"profile_id": p2.ID, "name": "Консультация", "unit": "ч", "unit_price": 60,
	}, cookies)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create work type failed: %d", resp.StatusCode)
	}

	// Ad-hoc work entry in P1 WITHOUT saving to catalog.
	resp, raw = doReq(t, client, http.MethodPost, env.ts.URL+"/api/work-entries", map[string]any{
		"profile_id":   p1.ID,
		"work_type_id": 0,
		"custom_name":  "Разовая диагностика",
		"unit":         "выезд",
		"unit_price":   120,
		"work_date":    "2026-12-07",
		"quantity":     2,
	}, cookies)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("expected 201 for ad-hoc entry, got %d: %s", resp.StatusCode, raw)
	}
	var entry1 struct {
		WorkTypeID   *int64  `json:"work_type_id"`
		WorkTypeName string  `json:"work_type_name"`
		Total        float64 `json:"total"`
	}
	_ = json.Unmarshal(raw, &entry1)
	if entry1.WorkTypeID != nil || entry1.WorkTypeName != "Разовая диагностика" || entry1.Total != 240 {
		t.Fatalf("unexpected ad-hoc entry response: %s", raw)
	}

	// P1 catalog should still be empty.
	resp, raw = doReq(t, client, http.MethodGet, fmt.Sprintf("%s/api/work-types?profile_id=%d", env.ts.URL, p1.ID), nil, cookies)
	var wtP1 []map[string]any
	_ = json.Unmarshal(raw, &wtP1)
	if len(wtP1) != 0 {
		t.Fatalf("expected 0 catalog items in P1, got %d", len(wtP1))
	}

	// Ad-hoc work entry in P1 WITH save_to_catalog=true.
	resp, raw = doReq(t, client, http.MethodPost, env.ts.URL+"/api/work-entries", map[string]any{
		"profile_id":      p1.ID,
		"work_type_id":    0,
		"custom_name":     "Протяжка кабеля",
		"unit":            "м",
		"unit_price":      5,
		"save_to_catalog": true,
		"work_date":       "2026-12-08",
		"quantity":        10,
	}, cookies)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("expected 201 for ad-hoc + save_to_catalog, got %d: %s", resp.StatusCode, raw)
	}

	// Query work-types across ALL profiles.
	resp, raw = doReq(t, client, http.MethodGet, env.ts.URL+"/api/work-types?profile_id=all", nil, cookies)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("list all work-types failed: %d: %s", resp.StatusCode, raw)
	}
	var allWts []struct {
		Name        string `json:"name"`
		ProfileName string `json:"profile_name"`
	}
	_ = json.Unmarshal(raw, &allWts)
	if len(allWts) != 2 {
		t.Fatalf("expected 2 work types across all profiles, got %d: %s", len(allWts), raw)
	}

	// Update settings with Telegram Group + Topic ID and rotating backup schedule.
	resp, raw = doReq(t, client, http.MethodPatch, env.ts.URL+"/api/settings", map[string]any{
		"telegram_notify_chat_id":   "-100555666777",
		"telegram_notify_thread_id": "19",
		"telegram_backup_enabled":   true,
		"telegram_backup_days":      []int{1, 3, 5},
		"telegram_backup_time":      "21:00",
		"telegram_backup_slots":     3,
	}, cookies)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("update telegram group/topic failed: %d: %s", resp.StatusCode, raw)
	}
	var stView struct {
		ChatID        string `json:"telegram_notify_chat_id"`
		ThreadID      string `json:"telegram_notify_thread_id"`
		BackupEnabled bool   `json:"telegram_backup_enabled"`
		BackupDays    []int  `json:"telegram_backup_days"`
		BackupTime    string `json:"telegram_backup_time"`
		BackupSlots   int    `json:"telegram_backup_slots"`
	}
	_ = json.Unmarshal(raw, &stView)
	if stView.ChatID != "-100555666777" || stView.ThreadID != "19" || !stView.BackupEnabled || len(stView.BackupDays) != 3 || stView.BackupTime != "21:00" || stView.BackupSlots != 3 {
		t.Fatalf("expected saved group/topic and backup schedule, got %s", raw)
	}
}

func TestLoginRateLimit(t *testing.T) {
	env := newTestEnv(t)
	client := &http.Client{}

	// Setup user first.
	resp, raw := doReq(t, client, http.MethodPost, env.ts.URL+"/api/auth/setup", map[string]any{
		"username": "owner",
		"password": "secret123",
	}, nil)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("setup failed: %d: %s", resp.StatusCode, raw)
	}

	// Exhaust 8 failed attempts.
	for i := 0; i < 8; i++ {
		resp, raw = doReq(t, client, http.MethodPost, env.ts.URL+"/api/auth/login", map[string]any{
			"username": "owner",
			"password": "wrong-password",
		}, nil)
		if resp.StatusCode != http.StatusUnauthorized {
			t.Fatalf("attempt %d expected 401, got %d: %s", i+1, resp.StatusCode, raw)
		}
	}

	// 9th attempt must be rate-limited (429).
	resp, raw = doReq(t, client, http.MethodPost, env.ts.URL+"/api/auth/login", map[string]any{
		"username": "owner",
		"password": "secret123",
	}, nil)
	if resp.StatusCode != http.StatusTooManyRequests {
		t.Fatalf("expected 429 rate limited, got %d: %s", resp.StatusCode, raw)
	}
}

func TestRegressionFixes(t *testing.T) {
	env := newTestEnv(t)
	client := &http.Client{}

	// Setup user & obtain session #1.
	resp, raw := doReq(t, client, http.MethodPost, env.ts.URL+"/api/auth/setup", map[string]any{
		"username": "owner",
		"password": "secret123",
	}, nil)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("setup failed: %d: %s", resp.StatusCode, raw)
	}
	cookies1 := resp.Cookies()

	// Login to obtain session #2.
	resp, raw = doReq(t, client, http.MethodPost, env.ts.URL+"/api/auth/login", map[string]any{
		"username": "owner",
		"password": "secret123",
	}, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("login2 failed: %d: %s", resp.StatusCode, raw)
	}
	cookies2 := resp.Cookies()

	// Change password via session #1 -> session #1 stays valid, session #2 revoked.
	resp, raw = doReq(t, client, http.MethodPatch, env.ts.URL+"/api/auth/credentials", map[string]any{
		"current_password": "secret123",
		"username":         "owner",
		"new_password":     "newsecret456",
	}, cookies1)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("update credentials failed: %d: %s", resp.StatusCode, raw)
	}
	resp, _ = doReq(t, client, http.MethodGet, env.ts.URL+"/api/profiles", nil, cookies1)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("current session should remain valid, got %d", resp.StatusCode)
	}
	resp, _ = doReq(t, client, http.MethodGet, env.ts.URL+"/api/profiles", nil, cookies2)
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("other session should be revoked after password change, got %d", resp.StatusCode)
	}

	// Settings validation rejects invalid currency and negative deadline_notify_days.
	resp, _ = doReq(t, client, http.MethodPatch, env.ts.URL+"/api/settings", map[string]any{
		"currency": "INVALID123",
	}, cookies1)
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400 for invalid currency, got %d", resp.StatusCode)
	}
	resp, _ = doReq(t, client, http.MethodPatch, env.ts.URL+"/api/settings", map[string]any{
		"deadline_notify_days": "-5",
	}, cookies1)
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400 for negative deadline_notify_days, got %d", resp.StatusCode)
	}

	// Create profile.
	resp, raw = doReq(t, client, http.MethodPost, env.ts.URL+"/api/profiles", map[string]any{
		"name": "Тест",
	}, cookies1)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create profile failed: %d: %s", resp.StatusCode, raw)
	}
	var prof struct {
		ID int64 `json:"id"`
	}
	_ = json.Unmarshal(raw, &prof)

	// Catalog partial update preserves description.
	resp, raw = doReq(t, client, http.MethodPost, env.ts.URL+"/api/work-types", map[string]any{
		"profile_id":  prof.ID,
		"name":        "Работа BYN",
		"unit":        "шт",
		"unit_price":  100,
		"currency":    "BYN",
		"description": "Важное описание",
	}, cookies1)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create wt1 failed: %d: %s", resp.StatusCode, raw)
	}
	var wt1 struct {
		ID          int64  `json:"id"`
		Description string `json:"description"`
	}
	_ = json.Unmarshal(raw, &wt1)
	resp, raw = doReq(t, client, http.MethodPut, fmt.Sprintf("%s/api/work-types/%d", env.ts.URL, wt1.ID), map[string]any{
		"unit_price": 120,
	}, cookies1)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("partial update wt1 failed: %d: %s", resp.StatusCode, raw)
	}
	_ = json.Unmarshal(raw, &wt1)
	if wt1.Description != "Важное описание" {
		t.Fatalf("expected description preserved on partial update, got %q", wt1.Description)
	}

	// Second work type in USD -> changing work_type_id on work entry updates currency too.
	resp, raw = doReq(t, client, http.MethodPost, env.ts.URL+"/api/work-types", map[string]any{
		"profile_id": prof.ID,
		"name":       "Работа USD",
		"unit":       "ч",
		"unit_price": 50,
		"currency":   "USD",
	}, cookies1)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create wt2 failed: %d: %s", resp.StatusCode, raw)
	}
	var wt2 struct {
		ID int64 `json:"id"`
	}
	_ = json.Unmarshal(raw, &wt2)

	resp, raw = doReq(t, client, http.MethodPost, env.ts.URL+"/api/work-entries", map[string]any{
		"profile_id":   prof.ID,
		"work_type_id": wt1.ID,
		"work_date":    "2026-11-10",
		"quantity":     1,
	}, cookies1)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create entry failed: %d: %s", resp.StatusCode, raw)
	}
	var entry struct {
		ID       int64  `json:"id"`
		Currency string `json:"currency"`
	}
	_ = json.Unmarshal(raw, &entry)
	resp, raw = doReq(t, client, http.MethodPut, fmt.Sprintf("%s/api/work-entries/%d", env.ts.URL, entry.ID), map[string]any{
		"work_type_id": wt2.ID,
	}, cookies1)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("update entry failed: %d: %s", resp.StatusCode, raw)
	}
	_ = json.Unmarshal(raw, &entry)
	if entry.Currency != "USD" {
		t.Fatalf("expected entry currency updated to USD, got %q", entry.Currency)
	}

	// CSV export contains Валюта column and USD value.
	resp, raw = doReq(t, client, http.MethodGet, env.ts.URL+"/api/export/csv?month=2026-11", nil, cookies1)
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(raw), ";Валюта;") || !strings.Contains(string(raw), ";USD;") {
		t.Fatalf("expected CSV with Валюта column and USD, got status=%d body=%s", resp.StatusCode, string(raw))
	}

	// Closed month blocks SetPaid for both work entries and accruals.
	resp, raw = doReq(t, client, http.MethodPost, env.ts.URL+"/api/accruals", map[string]any{
		"profile_id":   prof.ID,
		"year_month":   "2026-11",
		"accrual_type": "bonus",
		"title":        "Премия",
		"amount":       100,
		"accrual_date": "2026-11-15",
	}, cookies1)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create accrual failed: %d: %s", resp.StatusCode, raw)
	}
	var acc struct {
		ID int64 `json:"id"`
	}
	_ = json.Unmarshal(raw, &acc)

	resp, _ = doReq(t, client, http.MethodPost, env.ts.URL+"/api/periods/close", map[string]any{
		"profile_id": prof.ID,
		"year_month": "2026-11",
	}, cookies1)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("close month failed: %d", resp.StatusCode)
	}
	resp, _ = doReq(t, client, http.MethodPatch, fmt.Sprintf("%s/api/work-entries/%d/paid", env.ts.URL, entry.ID), map[string]any{
		"is_paid": true,
	}, cookies1)
	if resp.StatusCode != http.StatusConflict {
		t.Fatalf("expected 409 marking work entry paid in closed month, got %d", resp.StatusCode)
	}
	resp, _ = doReq(t, client, http.MethodPatch, fmt.Sprintf("%s/api/accruals/%d/paid", env.ts.URL, acc.ID), map[string]any{
		"is_paid": true,
	}, cookies1)
	if resp.StatusCode != http.StatusConflict {
		t.Fatalf("expected 409 marking accrual paid in closed month, got %d", resp.StatusCode)
	}

	// Case-insensitive Cyrillic search in orders.
	resp, raw = doReq(t, client, http.MethodPost, env.ts.URL+"/api/orders", map[string]any{
		"profile_id":  prof.ID,
		"title":       "МОНТАЖНЫЙ ШКАФ",
		"client_name": "ООО Вектор",
	}, cookies1)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create order failed: %d: %s", resp.StatusCode, raw)
	}
	resp, raw = doReq(t, client, http.MethodGet, env.ts.URL+"/api/orders?search=%D0%BC%D0%BE%D0%BD%D1%82%D0%B0%D0%B6", nil, cookies1)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("search orders failed: %d: %s", resp.StatusCode, raw)
	}
	var foundOrders []map[string]any
	_ = json.Unmarshal(raw, &foundOrders)
	if len(foundOrders) != 1 {
		t.Fatalf("expected 1 order matching lowercase Cyrillic search, got %d: %s", len(foundOrders), raw)
	}
}
