package accruals

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/avpdev/obol/internal/db"
	"github.com/avpdev/obol/internal/profiles"
)

type failTransport struct{}

func (failTransport) RoundTrip(*http.Request) (*http.Response, error) {
	return nil, errors.New("offline")
}

func newCalendarTestService(t *testing.T) (*Service, *profiles.Service, int64, context.Context) {
	t.Helper()
	conn, err := db.Open(filepath.Join(t.TempDir(), "calendar.sqlite"))
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	res, err := conn.Exec(`INSERT INTO users (username, password_hash) VALUES ('owner', 'x')`)
	if err != nil {
		t.Fatalf("insert user: %v", err)
	}
	userID, _ := res.LastInsertId()
	psvc := profiles.NewService(conn)
	svc := NewService(conn, psvc)
	t.Cleanup(func() { svc.calWG.Wait() })
	return svc, psvc, userID, context.Background()
}

func makeSalaryProfile(t *testing.T, ctx context.Context, psvc *profiles.Service, svc *Service, userID int64, mutate func(*profiles.PaymentRules), base float64) *profiles.Profile {
	t.Helper()
	cfg := profiles.DefaultSettings()
	cfg.PaymentRules.HasFixedSalary = true
	cfg.PaymentRules.ShowSalary = true
	cfg.PaymentRules.SalaryCounted = true
	cfg.PaymentRules.WorkdaysMask = "1111100"
	cfg.PaymentRules.SickPayPercent = 80
	cfg.PaymentRules.StudyPayPercent = 100
	cfg.PaymentRules.ExtraPayPercent = 100
	if mutate != nil {
		mutate(&cfg.PaymentRules)
	}
	prof, err := psvc.Create(ctx, userID, profiles.UpsertInput{Name: "Работа", Settings: &cfg})
	if err != nil {
		t.Fatalf("create profile: %v", err)
	}
	if err := svc.UpsertSalarySetting(ctx, userID, SalarySettingInput{ProfileID: prof.ID, BaseSalary: base, AutoAccrue: true}); err != nil {
		t.Fatalf("upsert salary: %v", err)
	}
	return prof
}

func TestProportionalSalaryWithExceptions(t *testing.T) {
	svc, psvc, userID, ctx := newCalendarTestService(t)
	prof := makeSalaryProfile(t, ctx, psvc, svc, userID, func(pr *profiles.PaymentRules) {
		pr.UseAttendanceCalendar = true
	}, 2000)

	// Feb 2026: 20 Mon-Fri days. 2 sick days (80%) + 1 unpaid day.
	for _, d := range []struct{ date, status string }{
		{"2026-02-02", DaySick}, {"2026-02-03", DaySick}, {"2026-02-04", DayUnpaid},
	} {
		if err := svc.SetDayStatuses(ctx, userID, DayStatusInput{ProfileID: prof.ID, WorkDate: d.date, Status: d.status}); err != nil {
			t.Fatalf("set %s: %v", d.date, err)
		}
	}
	cal, err := svc.GetMonthCalendar(ctx, userID, prof.ID, "2026-02")
	if err != nil {
		t.Fatalf("calendar: %v", err)
	}
	if cal.NormDays != 20 {
		t.Fatalf("norm days = %v, want 20", cal.NormDays)
	}
	if cal.PaidDays != 18.6 {
		t.Fatalf("paid days = %v, want 18.6", cal.PaidDays)
	}
	if cal.EffectiveCents != 186000 {
		t.Fatalf("effective = %d cents, want 186000 (1860.00 Br)", cal.EffectiveCents)
	}

	list, total, err := svc.ListProfileSalaries(ctx, userID, "2026-02", &prof.ID)
	if err != nil || len(list) != 1 {
		t.Fatalf("list salaries: %v len=%d", err, len(list))
	}
	if total != 186000 || list[0].EffectiveCents != 186000 {
		t.Fatalf("list total/effective = %d/%d, want 186000", total, list[0].EffectiveCents)
	}
}

func TestSalaryStartDateProRata(t *testing.T) {
	svc, psvc, userID, ctx := newCalendarTestService(t)
	prof := makeSalaryProfile(t, ctx, psvc, svc, userID, func(pr *profiles.PaymentRules) {
		pr.UseAttendanceCalendar = true
		pr.SalaryStartDate = "2026-01-16"
	}, 2200)

	cal, err := svc.GetMonthCalendar(ctx, userID, prof.ID, "2026-01")
	if err != nil {
		t.Fatalf("calendar: %v", err)
	}
	// Jan 2026 norm = 22 Mon-Fri days; from Fri Jan 16: 11 working days.
	if cal.NormDays != 22 || cal.PaidDays != 11 {
		t.Fatalf("norm/paid = %v/%v, want 22/11", cal.NormDays, cal.PaidDays)
	}
	if cal.EffectiveCents != 110000 {
		t.Fatalf("effective = %d, want 110000 (half of 2200)", cal.EffectiveCents)
	}
}

func TestSalaryNotCountedExcludedFromTotal(t *testing.T) {
	svc, psvc, userID, ctx := newCalendarTestService(t)
	prof := makeSalaryProfile(t, ctx, psvc, svc, userID, func(pr *profiles.PaymentRules) {
		pr.SalaryCounted = false
		pr.ShowSalary = false
	}, 1000)

	list, total, err := svc.ListProfileSalaries(ctx, userID, "2026-02", &prof.ID)
	if err != nil || len(list) != 1 {
		t.Fatalf("list: %v", err)
	}
	if list[0].EffectiveCents != 100000 {
		t.Fatalf("effective should stay visible in state: %d", list[0].EffectiveCents)
	}
	if total != 0 {
		t.Fatalf("uncounted salary leaked into total: %d", total)
	}
	if list[0].ShowSalary || list[0].SalaryCounted {
		t.Fatalf("flags not propagated: %+v", list[0])
	}
}

func TestProductionCalendarFallbackHolidays(t *testing.T) {
	jan := productionCalendarFallback(2026, time.January, "by")
	if jan["2026-01-01"] != 1 || jan["2026-01-07"] != 1 {
		t.Fatalf("Jan holidays wrong: 01=%d 07=%d", jan["2026-01-01"], jan["2026-01-07"])
	}
	if jan["2026-01-05"] != 0 { // Monday
		t.Fatalf("2026-01-05 should be working, got %d", jan["2026-01-05"])
	}
	if jan["2026-01-03"] != 1 { // Saturday
		t.Fatalf("2026-01-03 (Sat) should be off, got %d", jan["2026-01-03"])
	}
	// Non-BY offline fallback marks weekends off, without applying BY-specific holidays.
	janDE := productionCalendarFallback(2026, time.January, "de")
	if janDE["2026-01-02"] != 0 || janDE["2026-01-07"] != 0 {
		t.Fatalf("non-BY fallback should not apply BY holidays: 02=%d 07=%d", janDE["2026-01-02"], janDE["2026-01-07"])
	}
	if janDE["2026-01-03"] != 1 || janDE["2026-01-04"] != 1 {
		t.Fatalf("non-BY fallback should keep weekends off: 03=%d 04=%d", janDE["2026-01-03"], janDE["2026-01-04"])
	}
	// Radunitsa 2026 = Apr 21 (Orthodox Easter Apr 12 + 9 days).
	if !byHolidays(2026)["2026-04-21"] {
		t.Fatalf("Radunitsa 2026-04-21 missing, easter=%s", orthodoxEaster(2026).Format("2006-01-02"))
	}
}

func TestCalendarOfflineFallbackSource(t *testing.T) {
	svc, psvc, userID, ctx := newCalendarTestService(t)
	svc.httpClient = &http.Client{Transport: failTransport{}}
	prof := makeSalaryProfile(t, ctx, psvc, svc, userID, func(pr *profiles.PaymentRules) {
		pr.UseAttendanceCalendar = true
		pr.UseProductionCalendar = true
	}, 2000)

	cal, err := svc.GetMonthCalendar(ctx, userID, prof.ID, "2026-01")
	if err != nil {
		t.Fatalf("calendar: %v", err)
	}
	if cal.CalendarSource != "fallback" {
		t.Fatalf("source = %q, want fallback (offline)", cal.CalendarSource)
	}
	// Jan 1 2026 (Thu) is a holiday -> not scheduled despite Mon-Fri mask.
	for _, d := range cal.Days {
		if d.Date == "2026-01-01" && d.Scheduled {
			t.Fatalf("2026-01-01 holiday must not be scheduled")
		}
	}
	// 22 Mon-Fri days minus Jan 1, Jan 2 & Jan 7 holidays = 19.
	if cal.NormDays != 19 {
		t.Fatalf("norm = %v, want 19", cal.NormDays)
	}
}

func TestCurrentMonthSalaryAccruesOnlyUpToToday(t *testing.T) {
	svc, psvc, userID, ctx := newCalendarTestService(t)
	prof := makeSalaryProfile(t, ctx, psvc, svc, userID, func(pr *profiles.PaymentRules) {
		pr.UseAttendanceCalendar = true
	}, 2300)

	// Dec 2026 has 23 Mon-Fri days; as of Thu Dec 10, only 8 Mon-Fri days (1,2,3,4,7,8,9,10) have occurred.
	mc, err := svc.computeMonthAsOf(ctx, configFromRules(prof.Settings.PaymentRules), prof.ID, "2026-12", 230000, false, "2026-12-10")
	if err != nil {
		t.Fatalf("computeMonthAsOf: %v", err)
	}
	if mc.NormDays != 23 || mc.PaidDays != 8 || mc.EffectiveCents != 80000 {
		t.Fatalf("expected norm=23 paid=8 cents=80000, got norm=%v paid=%v cents=%d", mc.NormDays, mc.PaidDays, mc.EffectiveCents)
	}
}

func TestIsDayOffParsesContiguousAndCommaResponses(t *testing.T) {
	svc, _, _, ctx := newCalendarTestService(t)
	var seenCC []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seenCC = append(seenCC, r.URL.Query().Get("cc"))
		if r.URL.Query().Get("month") == "01" {
			_, _ = w.Write([]byte(strings.Repeat("0", 31)))
			return
		}
		_, _ = w.Write([]byte(strings.TrimSuffix(strings.Repeat("1,", 28), ",")))
	}))
	defer srv.Close()

	// Test parser via direct roundtrip rewrite cleanly.
	svc.httpClient = &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
		req2 := req.Clone(req.Context())
		req2.URL.Scheme = "http"
		req2.URL.Host = strings.TrimPrefix(srv.URL, "http://")
		return http.DefaultTransport.RoundTrip(req2)
	})}

	jan, err := svc.fetchIsDayOff(ctx, 2026, 1, "by")
	if err != nil || len(jan) != 31 || jan["2026-01-01"] != 0 {
		t.Fatalf("contiguous fetch failed: len=%d err=%v", len(jan), err)
	}
	feb, err := svc.fetchIsDayOff(ctx, 2026, 2, "ru")
	if err != nil || len(feb) != 28 || feb["2026-02-01"] != 1 {
		t.Fatalf("comma fetch failed: len=%d err=%v", len(feb), err)
	}
	if len(seenCC) != 2 || seenCC[0] != "by" || seenCC[1] != "ru" {
		t.Fatalf("expected cc query params [by ru], got %v", seenCC)
	}
}

func TestCalendarCountryPrecedenceAndCacheIsolation(t *testing.T) {
	svc, psvc, userID, ctx := newCalendarTestService(t)
	var seenCC []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cc := r.URL.Query().Get("cc")
		seenCC = append(seenCC, cc)
		// Mark all days working for "by" and day 1 off for "ru" to prove cache isolation.
		if cc == "ru" {
			_, _ = w.Write([]byte("1" + strings.Repeat("0", 30)))
			return
		}
		_, _ = w.Write([]byte(strings.Repeat("0", 31)))
	}))
	defer srv.Close()
	svc.httpClient = &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
		req2 := req.Clone(req.Context())
		req2.URL.Scheme = "http"
		req2.URL.Host = strings.TrimPrefix(srv.URL, "http://")
		return http.DefaultTransport.RoundTrip(req2)
	})}

	prof := makeSalaryProfile(t, ctx, psvc, svc, userID, func(pr *profiles.PaymentRules) {
		pr.UseAttendanceCalendar = true
		pr.UseProductionCalendar = true
	}, 2000)

	// Default -> "by": first call returns immediate fallback and populates cache in background.
	t.Setenv("OBOL_CALENDAR_COUNTRY", "")
	calBY, err := svc.GetMonthCalendar(ctx, userID, prof.ID, "2026-01")
	if err != nil {
		t.Fatalf("GetMonthCalendar default by: %v", err)
	}
	if calBY.CalendarCountry != "by" || calBY.CalendarSource != "fallback" {
		t.Fatalf("expected immediate fallback for cold cache, got country=%q source=%q", calBY.CalendarCountry, calBY.CalendarSource)
	}
	svc.calWG.Wait()
	calBY, err = svc.GetMonthCalendar(ctx, userID, prof.ID, "2026-01")
	if err != nil {
		t.Fatalf("GetMonthCalendar cached by: %v", err)
	}
	if calBY.CalendarCountry != "by" || calBY.CalendarSource != "isdayoff" || calBY.Days[0].CalendarKind != 0 {
		t.Fatalf("unexpected by calendar: country=%q source=%q day1=%d", calBY.CalendarCountry, calBY.CalendarSource, calBY.Days[0].CalendarKind)
	}

	// app_settings -> "ru" overrides default without reusing "by" cache.
	if _, err := svc.db.Exec(`INSERT INTO app_settings (key, value) VALUES ('calendar_country', 'ru')`); err != nil {
		t.Fatalf("insert calendar_country: %v", err)
	}
	calRU, err := svc.GetMonthCalendar(ctx, userID, prof.ID, "2026-01")
	if err != nil {
		t.Fatalf("GetMonthCalendar settings ru (cold): %v", err)
	}
	if calRU.CalendarCountry != "ru" || calRU.CalendarSource != "fallback" {
		t.Fatalf("expected immediate fallback for uncached ru, got country=%q source=%q", calRU.CalendarCountry, calRU.CalendarSource)
	}
	svc.calWG.Wait()
	calRU, err = svc.GetMonthCalendar(ctx, userID, prof.ID, "2026-01")
	if err != nil {
		t.Fatalf("GetMonthCalendar settings ru (cached): %v", err)
	}
	if calRU.CalendarCountry != "ru" || calRU.CalendarSource != "isdayoff" || calRU.Days[0].CalendarKind != 1 {
		t.Fatalf("unexpected ru calendar: country=%q source=%q day1=%d", calRU.CalendarCountry, calRU.CalendarSource, calRU.Days[0].CalendarKind)
	}

	// ENV -> "off" wins over app_settings ("ru") and skips network.
	prevCalls := len(seenCC)
	t.Setenv("OBOL_CALENDAR_COUNTRY", "off")
	calOff, err := svc.GetMonthCalendar(ctx, userID, prof.ID, "2026-01")
	if err != nil {
		t.Fatalf("GetMonthCalendar env off: %v", err)
	}
	svc.calWG.Wait()
	if calOff.CalendarCountry != "off" || calOff.CalendarSource != "off" {
		t.Fatalf("expected off calendar, got country=%q source=%q", calOff.CalendarCountry, calOff.CalendarSource)
	}
	if len(seenCC) != prevCalls {
		t.Fatalf("expected no upstream fetch when country=off, got %d extra calls", len(seenCC)-prevCalls)
	}
}

func TestCalendarNeverBlocksOnSlowUpstream(t *testing.T) {
	svc, psvc, userID, ctx := newCalendarTestService(t)
	done := make(chan struct{})
	t.Cleanup(func() { close(done) })
	svc.httpClient = &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
		select {
		case <-done:
			return nil, errors.New("cancelled")
		case <-req.Context().Done():
			return nil, req.Context().Err()
		case <-time.After(1500 * time.Millisecond):
			return nil, errors.New("slow")
		}
	})}
	prof := makeSalaryProfile(t, ctx, psvc, svc, userID, func(pr *profiles.PaymentRules) {
		pr.UseAttendanceCalendar = true
		pr.UseProductionCalendar = true
	}, 2000)

	start := time.Now()
	cal, err := svc.GetMonthCalendar(ctx, userID, prof.ID, "2026-12")
	elapsed := time.Since(start)
	if err != nil {
		t.Fatalf("calendar: %v", err)
	}
	if cal.CalendarSource != "fallback" {
		t.Fatalf("source = %q, want fallback", cal.CalendarSource)
	}
	if elapsed > 200*time.Millisecond {
		t.Fatalf("GetMonthCalendar blocked on slow upstream: %v", elapsed)
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestDayNoteEmptyStatusAndEvents(t *testing.T) {
	svc, psvc, userID, ctx := newCalendarTestService(t)
	prof := makeSalaryProfile(t, ctx, psvc, svc, userID, func(pr *profiles.PaymentRules) {
		pr.UseAttendanceCalendar = true
	}, 2000)

	// Regression: saving a note with empty status ("По графику") must not fail CHECK constraint.
	if err := svc.SetDayStatuses(ctx, userID, DayStatusInput{
		ProfileID: prof.ID,
		WorkDate:  "2026-12-03",
		Status:    "",
		Note:      "Выезд к клиенту",
	}); err != nil {
		t.Fatalf("SetDayStatuses with empty status and note: %v", err)
	}

	// Multiple important events on the same day.
	ev1, err := svc.AddDayEvent(ctx, userID, DayEventInput{
		ProfileID: prof.ID,
		WorkDate:  "2026-12-05",
		Title:     "Сдал этап",
	})
	if err != nil {
		t.Fatalf("AddDayEvent 1: %v", err)
	}
	ev2, err := svc.AddDayEvent(ctx, userID, DayEventInput{
		ProfileID: prof.ID,
		WorkDate:  "2026-12-05",
		Title:     "Созвон с заказчиком",
	})
	if err != nil {
		t.Fatalf("AddDayEvent 2: %v", err)
	}

	cal, err := svc.GetMonthCalendar(ctx, userID, prof.ID, "2026-12")
	if err != nil {
		t.Fatalf("GetMonthCalendar: %v", err)
	}
	var found bool
	for _, d := range cal.Days {
		if d.Date == "2026-12-05" {
			found = true
			if len(d.Events) != 2 || d.Events[0].Title != "Сдал этап" || d.Events[1].Title != "Созвон с заказчиком" {
				t.Fatalf("unexpected events on 2026-12-05: %+v", d.Events)
			}
		}
	}
	if !found {
		t.Fatalf("2026-12-05 not found in calendar")
	}

	if err := svc.DeleteDayEvent(ctx, userID, ev1.ID); err != nil {
		t.Fatalf("DeleteDayEvent: %v", err)
	}
	cal2, err := svc.GetMonthCalendar(ctx, userID, prof.ID, "2026-12")
	if err != nil {
		t.Fatalf("GetMonthCalendar after delete: %v", err)
	}
	for _, d := range cal2.Days {
		if d.Date == "2026-12-05" {
			if len(d.Events) != 1 || d.Events[0].ID != ev2.ID {
				t.Fatalf("expected only ev2 after delete, got %+v", d.Events)
			}
		}
	}
}
