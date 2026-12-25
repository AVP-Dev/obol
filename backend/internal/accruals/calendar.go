package accruals

import (
	"context"
	"fmt"
	"io"
	"math"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/avpdev/obol/internal/model"
	"github.com/avpdev/obol/internal/profiles"
)

const (
	DayWorked   = "worked"
	DayWorking  = "working"
	DayOff      = "day_off"
	DayUnpaid   = "unpaid"
	DayVacation = "vacation"
	DaySick     = "sick"
	DayStudy    = "study"
	DayExtra    = "extra"
)

func IsValidDayStatus(s string) bool {
	switch s {
	case DayWorked, DayWorking, DayOff, DayUnpaid, DayVacation, DaySick, DayStudy, DayExtra:
		return true
	default:
		return false
	}
}

type DayEvent struct {
	ID       int64  `json:"id"`
	WorkDate string `json:"work_date"`
	Title    string `json:"title"`
}

type DayEventInput struct {
	ProfileID int64  `json:"profile_id"`
	WorkDate  string `json:"work_date"`
	Title     string `json:"title"`
}

type CalendarDay struct {
	Date         string     `json:"date"`
	Weekday      int        `json:"weekday"`
	Scheduled    bool       `json:"scheduled"`
	CalendarKind int        `json:"calendar_kind"`
	Status       string     `json:"status,omitempty"`
	Note         string     `json:"note,omitempty"`
	Events       []DayEvent `json:"events,omitempty"`
}

type MonthCalendar struct {
	YearMonth       string        `json:"year_month"`
	ProfileID       int64         `json:"profile_id"`
	Days            []CalendarDay `json:"days"`
	NormDays        float64       `json:"norm_days"`
	PaidDays        float64       `json:"paid_days"`
	EffectiveCents  int64         `json:"effective_cents"`
	EffectiveAmount float64       `json:"effective_amount"`
	CalendarSource  string        `json:"calendar_source"`
	CalendarCountry string        `json:"calendar_country,omitempty"`
}

type DayStatusInput struct {
	ProfileID int64  `json:"profile_id"`
	WorkDate  string `json:"work_date,omitempty"`
	FromDate  string `json:"from_date,omitempty"`
	ToDate    string `json:"to_date,omitempty"`
	Status    string `json:"status"`
	Note      string `json:"note"`
}

type attendanceConfig struct {
	WorkdaysMask          string
	StartDate             string
	SickPayPercent        float64
	StudyPayPercent       float64
	ExtraPayPercent       float64
	UseProductionCalendar bool
	UseAttendanceCalendar bool
}

func configFromRules(pr profiles.PaymentRules) attendanceConfig {
	mask := pr.WorkdaysMask
	if len(mask) != 7 {
		mask = "1111100"
	}
	return attendanceConfig{
		WorkdaysMask:          mask,
		StartDate:             pr.SalaryStartDate,
		SickPayPercent:        pr.SickPayPercent,
		StudyPayPercent:       pr.StudyPayPercent,
		ExtraPayPercent:       pr.ExtraPayPercent,
		UseProductionCalendar: pr.UseProductionCalendar,
		UseAttendanceCalendar: pr.UseAttendanceCalendar,
	}
}

func isoWeekday(t time.Time) int {
	d := int(t.Weekday())
	if d == 0 {
		return 7
	}
	return d
}

func isStandardWeek(mask string) bool { return mask == "1111100" }

// scheduledDay: manual worked/working/day_off win. With BY production calendar,
// weekday holidays override the mask; transfer working Sat/Sun (kind=0) count
// only for the standard Mon-Fri week. Custom masks keep their own schedule.
func scheduledDay(t time.Time, cfg attendanceConfig, kind int, hasKind bool, status string) bool {
	if status == DayWorked || status == DayWorking {
		return true
	}
	if status == DayOff {
		return false
	}
	wd := isoWeekday(t)
	scheduled := cfg.WorkdaysMask[wd-1] == '1'
	if !cfg.UseProductionCalendar || !hasKind {
		return scheduled
	}
	if kind == 1 && wd >= 1 && wd <= 5 {
		return false
	}
	if (kind == 0 || kind == 2) && wd >= 6 && isStandardWeek(cfg.WorkdaysMask) {
		return true
	}
	return scheduled
}

type dayStatusRow struct {
	status string
	note   string
}

func (s *Service) loadDayStatuses(ctx context.Context, profileID int64, ym string) (map[string]dayStatusRow, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT work_date, status, note FROM profile_day_statuses
		WHERE profile_id = ? AND work_date >= ? AND work_date < ?
	`, profileID, ym+"-01", nextMonthYM(ym)+"-01")
	if err != nil {
		return nil, fmt.Errorf("load day statuses: %w", err)
	}
	defer rows.Close()
	out := map[string]dayStatusRow{}
	for rows.Next() {
		var d string
		var r dayStatusRow
		if err := rows.Scan(&d, &r.status, &r.note); err != nil {
			return nil, err
		}
		out[d] = r
	}
	return out, rows.Err()
}

func (s *Service) loadDayEvents(ctx context.Context, profileID int64, ym string) (map[string][]DayEvent, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, work_date, title FROM profile_day_events
		WHERE profile_id = ? AND work_date >= ? AND work_date < ?
		ORDER BY id ASC
	`, profileID, ym+"-01", nextMonthYM(ym)+"-01")
	if err != nil {
		return nil, fmt.Errorf("load day events: %w", err)
	}
	defer rows.Close()
	out := map[string][]DayEvent{}
	for rows.Next() {
		var ev DayEvent
		if err := rows.Scan(&ev.ID, &ev.WorkDate, &ev.Title); err != nil {
			return nil, err
		}
		out[ev.WorkDate] = append(out[ev.WorkDate], ev)
	}
	return out, rows.Err()
}

func nextMonthYM(ym string) string {
	t, err := time.Parse("2006-01", ym)
	if err != nil {
		return ym
	}
	return t.AddDate(0, 1, 0).Format("2006-01")
}

func daysInMonth(year int, month time.Month) int {
	return time.Date(year, month+1, 0, 0, 0, 0, 0, time.UTC).Day()
}

// --- BY production calendar: fallback (fixed holidays + Radunitsa) ---

func orthodoxEaster(year int) time.Time {
	// Meeus/Julian algorithm, returns Orthodox Easter Sunday (Gregorian date).
	a := year % 4
	b := year % 7
	c := year % 19
	d := (19*c + 15) % 30
	e := (2*a + 4*b - d + 34) % 7
	month := (d + e + 114) / 31 // 3=March, 4=April (Julian)
	day := ((d + e + 114) % 31) + 1
	julian := time.Date(year, time.Month(month), day, 0, 0, 0, 0, time.UTC)
	return julian.AddDate(0, 0, 13) // Julian -> Gregorian offset in 1900-2099
}

func byHolidays(year int) map[string]bool {
	out := map[string]bool{}
	fixed := []string{"01-01", "01-02", "01-07", "03-08", "05-01", "05-09", "07-03", "11-07", "12-25"}
	for _, md := range fixed {
		out[fmt.Sprintf("%04d-%s", year, md)] = true
	}
	// Radunitsa: 9th day after Orthodox Easter Sunday (2nd Tuesday after Easter).
	out[orthodoxEaster(year).AddDate(0, 0, 9).Format("2006-01-02")] = true
	return out
}

// productionCalendarFallback returns day->kind without network.
// For Belarus ("by"), weekends and fixed BY holidays (+ Radunitsa) are off;
// for other countries only weekends (Sat/Sun) are marked off offline.
func productionCalendarFallback(year int, month time.Month, country string) map[string]int {
	dim := daysInMonth(year, month)
	var holidays map[string]bool
	if country == model.DefaultCalendarCountry {
		holidays = byHolidays(year)
	}
	out := make(map[string]int, dim)
	for d := 1; d <= dim; d++ {
		t := time.Date(year, month, d, 0, 0, 0, 0, time.UTC)
		date := t.Format("2006-01-02")
		kind := 0
		if isoWeekday(t) >= 6 || holidays[date] {
			kind = 1
		}
		out[date] = kind
	}
	return out
}

// resolveCalendarCountry reads OBOL_CALENDAR_COUNTRY (highest priority),
// then app_settings.calendar_country, falling back to "by".
func (s *Service) resolveCalendarCountry(ctx context.Context) string {
	var dbVal string
	_ = s.db.QueryRowContext(ctx, `SELECT value FROM app_settings WHERE key = 'calendar_country'`).Scan(&dbVal)
	cc, _ := model.ResolveCalendarCountry(os.Getenv("OBOL_CALENDAR_COUNTRY"), dbVal)
	return cc
}

// InvalidateCalendarCache clears in-memory fetch cooldowns after settings change.
func (s *Service) InvalidateCalendarCache() {
	s.calMu.Lock()
	defer s.calMu.Unlock()
	s.calFailAt = map[string]time.Time{}
	s.calGlobalFailAt = time.Time{}
}

// --- isdayoff.ru fetch + SQLite cache ---

func (s *Service) fetchIsDayOff(ctx context.Context, year, month int, country string) (map[string]int, error) {
	client := s.calendarHTTPClient()
	if client == nil {
		client = http.DefaultClient
	}
	u := fmt.Sprintf("https://isdayoff.ru/api/getdata?year=%04d&month=%02d&cc=%s&delimeter=%%2C", year, month, country)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("isdayoff status %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return nil, err
	}
	raw := strings.TrimSpace(string(body))
	var parts []string
	if strings.Contains(raw, ",") {
		parts = strings.Split(raw, ",")
	} else {
		// Fallback when upstream ignores delimeter and returns contiguous digits e.g. "000011...".
		parts = strings.Split(raw, "")
	}
	dim := daysInMonth(year, time.Month(month))
	if len(parts) < dim {
		return nil, fmt.Errorf("isdayoff returned %d days, want %d", len(parts), dim)
	}
	out := make(map[string]int, dim)
	for i := 0; i < dim; i++ {
		k, err := strconv.Atoi(strings.TrimSpace(parts[i]))
		if err != nil || k < 0 || k > 2 {
			return nil, fmt.Errorf("isdayoff bad kind %q", parts[i])
		}
		date := time.Date(year, time.Month(month), i+1, 0, 0, 0, 0, time.UTC).Format("2006-01-02")
		out[date] = k
	}
	return out, nil
}

func (s *Service) calendarHTTPClient() *http.Client {
	if s.httpClient != nil {
		return s.httpClient
	}
	return &http.Client{Timeout: 2 * time.Second}
}

func calendarCacheSource(country string) string {
	return "isdayoff:" + country
}

func (s *Service) cachedCalendarKinds(ctx context.Context, ym, country string) (map[string]int, bool) {
	src := calendarCacheSource(country)
	legacySrc := src
	if country == model.DefaultCalendarCountry {
		legacySrc = "isdayoff"
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT day_date, kind FROM production_calendar_cache
		WHERE year_month = ? AND (source = ? OR source = ?)
	`, ym, src, legacySrc)
	if err != nil {
		return nil, false
	}
	defer rows.Close()
	out := map[string]int{}
	for rows.Next() {
		var d string
		var k int
		if err := rows.Scan(&d, &k); err == nil {
			out[d] = k
		}
	}
	t, err := time.Parse("2006-01", ym)
	if err != nil {
		return out, false
	}
	return out, len(out) >= daysInMonth(t.Year(), t.Month())
}

// productionKinds returns day kinds immediately from SQLite cache or offline fallback.
// When fetch=true (calendar view) and cache is cold, it schedules a single deduplicated
// background fetch to isdayoff.ru so opening or switching months never blocks on the network.
func (s *Service) productionKinds(ctx context.Context, ym, country string, fetch bool) (map[string]int, string) {
	if country == "off" {
		return map[string]int{}, "off"
	}
	t, err := time.Parse("2006-01", ym)
	if err != nil {
		return map[string]int{}, "none"
	}
	if kinds, full := s.cachedCalendarKinds(ctx, ym, country); full {
		return kinds, "isdayoff"
	}
	if fetch {
		s.scheduleCalendarFetch(t.Year(), int(t.Month()), ym, country)
	}
	return productionCalendarFallback(t.Year(), t.Month(), country), "fallback"
}

func (s *Service) scheduleCalendarFetch(year, month int, ym, country string) {
	failKey := country + ":" + ym
	s.calMu.Lock()
	if s.calInFlight == nil {
		s.calInFlight = map[string]bool{}
	}
	if s.calInFlight[failKey] {
		s.calMu.Unlock()
		return
	}
	if s.calFailAt != nil {
		if at, ok := s.calFailAt[failKey]; ok && time.Since(at) < time.Hour {
			s.calMu.Unlock()
			return
		}
	}
	if !s.calGlobalFailAt.IsZero() && time.Since(s.calGlobalFailAt) < 2*time.Minute {
		s.calMu.Unlock()
		return
	}
	s.calInFlight[failKey] = true
	s.calWG.Add(1)
	s.calMu.Unlock()

	go func() {
		defer func() {
			s.calMu.Lock()
			delete(s.calInFlight, failKey)
			s.calMu.Unlock()
			s.calWG.Done()
		}()

		fetchCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		kinds, ferr := s.fetchIsDayOff(fetchCtx, year, month, country)
		cancel()
		if ferr != nil {
			s.markCalendarFetchFailed(failKey, true)
			return
		}

		// Skip writing if the user switched calendar country while fetch was in flight.
		dbCtx, dbCancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer dbCancel()
		if curCountry := s.resolveCalendarCountry(dbCtx); curCountry != country {
			return
		}
		if err := s.saveCalendarKinds(dbCtx, ym, country, kinds); err != nil {
			return
		}
		s.calMu.Lock()
		s.calGlobalFailAt = time.Time{}
		if s.calFailAt != nil {
			delete(s.calFailAt, failKey)
		}
		s.calMu.Unlock()
	}()
}

func (s *Service) saveCalendarKinds(ctx context.Context, ym, country string, kinds map[string]int) error {
	src := calendarCacheSource(country)
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	stmt, err := tx.PrepareContext(ctx, `
		INSERT INTO production_calendar_cache (year_month, day_date, kind, source)
		VALUES (?, ?, ?, ?)
		ON CONFLICT(year_month, day_date) DO UPDATE SET kind = excluded.kind, source = excluded.source, updated_at = strftime('%Y-%m-%dT%H:%M:%SZ', 'now')
	`)
	if err != nil {
		return err
	}
	defer stmt.Close()
	for date, kind := range kinds {
		if _, err := stmt.ExecContext(ctx, ym, date, kind, src); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (s *Service) markCalendarFetchFailed(failKey string, global bool) {
	s.calMu.Lock()
	defer s.calMu.Unlock()
	if s.calFailAt == nil {
		s.calFailAt = map[string]time.Time{}
	}
	now := time.Now()
	s.calFailAt[failKey] = now
	if global {
		s.calGlobalFailAt = now
	}
}

// --- Month computation ---

func (s *Service) computeMonth(ctx context.Context, cfg attendanceConfig, profileID int64, ym string, baseSalaryCents int64, fetch bool) (*MonthCalendar, error) {
	return s.computeMonthAsOf(ctx, cfg, profileID, ym, baseSalaryCents, fetch, time.Now().Format("2006-01-02"))
}

func (s *Service) computeMonthAsOf(ctx context.Context, cfg attendanceConfig, profileID int64, ym string, baseSalaryCents int64, fetch bool, asOfDate string) (*MonthCalendar, error) {
	_, _, normYM, err := model.MonthBounds(ym)
	if err != nil {
		return nil, err
	}
	ym = normYM
	t, _ := time.Parse("2006-01", ym)
	dim := daysInMonth(t.Year(), t.Month())

	statuses, err := s.loadDayStatuses(ctx, profileID, ym)
	if err != nil {
		return nil, err
	}
	eventsByDate, err := s.loadDayEvents(ctx, profileID, ym)
	if err != nil {
		return nil, err
	}
	country := s.resolveCalendarCountry(ctx)
	kinds := map[string]int{}
	source := "off"
	if cfg.UseProductionCalendar && country != "off" {
		kinds, source = s.productionKinds(ctx, ym, country, fetch)
	}

	mc := &MonthCalendar{YearMonth: ym, ProfileID: profileID, CalendarSource: source, CalendarCountry: country}
	var norm, paid float64
	startDate := cfg.StartDate
	for d := 1; d <= dim; d++ {
		day := time.Date(t.Year(), t.Month(), d, 0, 0, 0, 0, time.UTC)
		date := day.Format("2006-01-02")
		kind, hasKind := kinds[date]
		kindVal := -1
		if hasKind {
			kindVal = kind
		}
		st := statuses[date]
		sched := scheduledDay(day, cfg, kind, hasKind, st.status)
		cd := CalendarDay{Date: date, Weekday: isoWeekday(day), Scheduled: sched, CalendarKind: kindVal, Status: st.status, Note: st.note, Events: eventsByDate[date]}
		mc.Days = append(mc.Days, cd)
		if sched {
			norm++
		}
		if (startDate != "" && date < startDate) || (asOfDate != "" && date > asOfDate) {
			continue
		}
		if st.status == DayExtra && !sched {
			paid += cfg.ExtraPayPercent / 100.0
			continue
		}
		if !sched {
			continue
		}
		switch st.status {
		case DayUnpaid, DayOff:
			// 0 - note DayOff already makes sched=false, kept for clarity
		case DaySick:
			paid += cfg.SickPayPercent / 100.0
		case DayStudy:
			paid += cfg.StudyPayPercent / 100.0
		case DayExtra:
			paid += cfg.ExtraPayPercent / 100.0
		default: // worked, working, vacation, empty
			paid++
		}
	}
	mc.NormDays = norm
	mc.PaidDays = math.Round(paid*100) / 100
	if norm > 0 && baseSalaryCents > 0 {
		mc.EffectiveCents = int64(math.Round(float64(baseSalaryCents) * paid / norm))
	}
	mc.EffectiveAmount = model.CentsToFloat(mc.EffectiveCents)
	return mc, nil
}

// GetMonthCalendar builds the attendance calendar for one profile/month.
// Network fetch of the BY production calendar happens here (not in salary calc).
func (s *Service) GetMonthCalendar(ctx context.Context, userID, profileID int64, ym string) (*MonthCalendar, error) {
	if err := s.profiles.VerifyOwnership(ctx, userID, profileID); err != nil {
		return nil, err
	}
	prof, err := s.profiles.Get(ctx, userID, profileID)
	if err != nil {
		return nil, err
	}
	var baseCents int64
	err = s.db.QueryRowContext(ctx, `SELECT COALESCE(base_salary_cents,0) FROM salary_settings WHERE profile_id = ?`, profileID).Scan(&baseCents)
	if err != nil {
		baseCents = 0
	}
	return s.computeMonth(ctx, configFromRules(prof.Settings.PaymentRules), profileID, ym, baseCents, true)
}

// SetDayStatuses applies a status to one date or a range. Empty status deletes
// the exception (back to schedule). Closed months are rejected.
func (s *Service) SetDayStatuses(ctx context.Context, userID int64, input DayStatusInput) error {
	if err := s.profiles.VerifyOwnership(ctx, userID, input.ProfileID); err != nil {
		return err
	}
	status := strings.TrimSpace(input.Status)
	if status != "" && !IsValidDayStatus(status) {
		return model.NewValidationError("недопустимый статус дня")
	}
	from := strings.TrimSpace(input.FromDate)
	to := strings.TrimSpace(input.ToDate)
	if from == "" {
		from = strings.TrimSpace(input.WorkDate)
	}
	if to == "" {
		to = from
	}
	if from == "" {
		return model.NewValidationError("укажите дату дня")
	}
	fromDate, err := time.Parse("2006-01-02", from)
	if err != nil {
		return model.NewValidationError("некорректная дата, ожидается формат YYYY-MM-DD")
	}
	toDate, err := time.Parse("2006-01-02", to)
	if err != nil {
		return model.NewValidationError("некорректная конечная дата")
	}
	if toDate.Before(fromDate) {
		return model.NewValidationError("конечная дата раньше начальной")
	}
	if toDate.Sub(fromDate) > 366*24*time.Hour {
		return model.NewValidationError("диапазон слишком большой")
	}
	for d := fromDate; !d.After(toDate); d = d.AddDate(0, 0, 1) {
		date := d.Format("2006-01-02")
		if err := s.EnsureMonthOpen(ctx, userID, input.ProfileID, date[:7]); err != nil {
			return err
		}
		note := strings.TrimSpace(input.Note)
		if status == "" && note == "" {
			if _, err := s.db.ExecContext(ctx, `DELETE FROM profile_day_statuses WHERE profile_id = ? AND work_date = ?`, input.ProfileID, date); err != nil {
				return err
			}
			continue
		}
		if _, err := s.db.ExecContext(ctx, `
			INSERT INTO profile_day_statuses (profile_id, work_date, status, note)
			VALUES (?, ?, ?, ?)
			ON CONFLICT(profile_id, work_date) DO UPDATE SET status = excluded.status, note = excluded.note, updated_at = strftime('%Y-%m-%dT%H:%M:%SZ', 'now')
		`, input.ProfileID, date, status, note); err != nil {
			return err
		}
	}
	return nil
}

// AddDayEvent appends an important event/note to a specific day.
func (s *Service) AddDayEvent(ctx context.Context, userID int64, input DayEventInput) (*DayEvent, error) {
	if err := s.profiles.VerifyOwnership(ctx, userID, input.ProfileID); err != nil {
		return nil, err
	}
	workDate := strings.TrimSpace(input.WorkDate)
	if _, err := time.Parse("2006-01-02", workDate); err != nil {
		return nil, model.NewValidationError("некорректная дата, ожидается формат YYYY-MM-DD")
	}
	title := strings.TrimSpace(input.Title)
	if title == "" {
		return nil, model.NewValidationError("введите текст события")
	}
	if err := s.EnsureMonthOpen(ctx, userID, input.ProfileID, workDate[:7]); err != nil {
		return nil, err
	}
	res, err := s.db.ExecContext(ctx, `
		INSERT INTO profile_day_events (profile_id, work_date, title)
		VALUES (?, ?, ?)
	`, input.ProfileID, workDate, title)
	if err != nil {
		return nil, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return nil, err
	}
	return &DayEvent{ID: id, WorkDate: workDate, Title: title}, nil
}

// DeleteDayEvent removes an important event by ID after verifying ownership and open period.
func (s *Service) DeleteDayEvent(ctx context.Context, userID, eventID int64) error {
	var profileID int64
	var workDate string
	err := s.db.QueryRowContext(ctx, `SELECT profile_id, work_date FROM profile_day_events WHERE id = ?`, eventID).Scan(&profileID, &workDate)
	if err != nil {
		return fmt.Errorf("%w: событие не найдено", model.ErrNotFound)
	}
	if err := s.profiles.VerifyOwnership(ctx, userID, profileID); err != nil {
		return err
	}
	if len(workDate) >= 7 {
		if err := s.EnsureMonthOpen(ctx, userID, profileID, workDate[:7]); err != nil {
			return err
		}
	}
	_, err = s.db.ExecContext(ctx, `DELETE FROM profile_day_events WHERE id = ?`, eventID)
	return err
}
