package settings

import (
	"bytes"
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/csv"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/avpdev/obol/internal/db"
	"github.com/avpdev/obol/internal/model"
	"github.com/avpdev/obol/internal/profiles"
)

const (
	KeyCurrency               = "currency"
	KeyDefaultTheme           = "default_theme"
	KeyTelegramBotToken       = "telegram_bot_token"
	KeyTelegramBotUsername    = "telegram_bot_username"
	KeyTelegramLinkThreadID   = "telegram_link_thread_id"
	KeyTelegramNotifyChatID   = "telegram_notify_chat_id"
	KeyTelegramNotifyThreadID = "telegram_notify_thread_id"
	KeyTelegramBackupEnabled  = "telegram_backup_enabled"
	KeyTelegramBackupDays     = "telegram_backup_days"
	KeyTelegramBackupTime     = "telegram_backup_time"
	KeyTelegramBackupSlots    = "telegram_backup_slots"
	KeyTelegramBackupState    = "telegram_backup_state"
	KeyAppUpdateNotifyState   = "app_update_notify_state"
	KeyDeadlineNotifyDays     = "deadline_notify_days"
	KeyLastBackupAt           = "last_backup_at"
	KeyCalendarCountry        = "calendar_country"
)

type TelegramBackupState struct {
	NextSlot     int     `json:"next_slot"`
	MessageIDs   []int64 `json:"message_ids"`
	LastSentDate string  `json:"last_sent_date,omitempty"`
	LastSentAt   string  `json:"last_sent_at,omitempty"`
	LastError    string  `json:"last_error,omitempty"`
}

type TelegramLinkInfo struct {
	Linked               bool   `json:"linked"`
	TelegramUserID       int64  `json:"telegram_user_id,omitempty"`
	TelegramUsername     string `json:"telegram_username,omitempty"`
	ActiveProfileID      *int64 `json:"active_profile_id,omitempty"`
	ActiveProfileName    string `json:"active_profile_name,omitempty"`
	LinkCode             string `json:"link_code,omitempty"`
	LinkCodeExpiresAt    string `json:"link_code_expires_at,omitempty"`
	NotificationsEnabled bool   `json:"notifications_enabled"`
	LinkedAt             string `json:"linked_at,omitempty"`
}

type AppSettingsView struct {
	Currency               string              `json:"currency"`
	DefaultTheme           string              `json:"default_theme"`
	CalendarCountry        string              `json:"calendar_country"`
	CalendarCountrySource  string              `json:"calendar_country_source"`
	TelegramBotConfigured  bool                `json:"telegram_bot_configured"`
	TelegramBotTokenMasked string              `json:"telegram_bot_token_masked"`
	TelegramBotUsername    string              `json:"telegram_bot_username"`
	TelegramNotifyChatID   string              `json:"telegram_notify_chat_id"`
	TelegramNotifyThreadID string              `json:"telegram_notify_thread_id"`
	TelegramBackupEnabled  bool                `json:"telegram_backup_enabled"`
	TelegramBackupDays     []int               `json:"telegram_backup_days"`
	TelegramBackupTime     string              `json:"telegram_backup_time"`
	TelegramBackupSlots    int                 `json:"telegram_backup_slots"`
	TelegramBackupState    TelegramBackupState `json:"telegram_backup_state"`
	DeadlineNotifyDays     string              `json:"deadline_notify_days"`
	DBSizeBytes            int64               `json:"db_size_bytes"`
	LastBackupAt           string              `json:"last_backup_at"`
	TelegramLink           TelegramLinkInfo    `json:"telegram_link"`
}

type UpdateSettingsInput struct {
	Currency               *string `json:"currency,omitempty"`
	DefaultTheme           *string `json:"default_theme,omitempty"`
	CalendarCountry        *string `json:"calendar_country,omitempty"`
	TelegramBotToken       *string `json:"telegram_bot_token,omitempty"`
	TelegramBotUsername    *string `json:"telegram_bot_username,omitempty"`
	TelegramNotifyChatID   *string `json:"telegram_notify_chat_id,omitempty"`
	TelegramNotifyThreadID *string `json:"telegram_notify_thread_id,omitempty"`
	TelegramBackupEnabled  *bool   `json:"telegram_backup_enabled,omitempty"`
	TelegramBackupDays     []int   `json:"telegram_backup_days,omitempty"`
	TelegramBackupTime     *string `json:"telegram_backup_time,omitempty"`
	TelegramBackupSlots    *int    `json:"telegram_backup_slots,omitempty"`
	DeadlineNotifyDays     *string `json:"deadline_notify_days,omitempty"`
	NotificationsEnable    *bool   `json:"notifications_enabled,omitempty"`
}

type Service struct {
	conn   *sql.DB
	dbPath string
}

func NewService(conn *sql.DB, dbPath string) *Service {
	return &Service{conn: conn, dbPath: dbPath}
}

func (s *Service) GetAppSetting(ctx context.Context, key, fallback string) (string, error) {
	var val string
	err := s.conn.QueryRowContext(ctx, `SELECT value FROM app_settings WHERE key = ?`, key).Scan(&val)
	if errors.Is(err, sql.ErrNoRows) {
		return fallback, nil
	}
	if err != nil {
		return fallback, err
	}
	return val, nil
}

func (s *Service) SetAppSetting(ctx context.Context, key, val string) error {
	_, err := s.conn.ExecContext(ctx, `
		INSERT INTO app_settings (key, value, updated_at)
		VALUES (?, ?, strftime('%Y-%m-%dT%H:%M:%SZ', 'now'))
		ON CONFLICT(key) DO UPDATE SET
			value = excluded.value,
			updated_at = excluded.updated_at
	`, key, val)
	return err
}

func (s *Service) GetView(ctx context.Context, userID int64) (*AppSettingsView, error) {
	currency, _ := s.GetAppSetting(ctx, KeyCurrency, "BYN")
	theme, _ := s.GetAppSetting(ctx, KeyDefaultTheme, "light")
	dbCalCountry, _ := s.GetAppSetting(ctx, KeyCalendarCountry, "")
	calCountry, calCountrySource := model.ResolveCalendarCountry(os.Getenv("OBOL_CALENDAR_COUNTRY"), dbCalCountry)
	botToken, _ := s.GetAppSetting(ctx, KeyTelegramBotToken, os.Getenv("TELEGRAM_BOT_TOKEN"))
	botUser, _ := s.GetAppSetting(ctx, KeyTelegramBotUsername, "")
	notifyChatID, _ := s.GetAppSetting(ctx, KeyTelegramNotifyChatID, "")
	notifyThreadID, _ := s.GetAppSetting(ctx, KeyTelegramNotifyThreadID, "")
	backupEnabled, backupDays, backupTime, backupSlots, backupState := s.GetTelegramBackupConfig(ctx)
	notifyDays, _ := s.GetAppSetting(ctx, KeyDeadlineNotifyDays, "1")
	lastBackup, _ := s.GetAppSetting(ctx, KeyLastBackupAt, "")

	var dbSize int64
	if s.dbPath != "" && s.dbPath != ":memory:" {
		if info, err := os.Stat(s.dbPath); err == nil {
			dbSize = info.Size()
		}
	}

	linkInfo, err := s.GetTelegramLink(ctx, userID)
	if err != nil {
		return nil, err
	}

	return &AppSettingsView{
		Currency:               currency,
		DefaultTheme:           theme,
		CalendarCountry:        calCountry,
		CalendarCountrySource:  calCountrySource,
		TelegramBotConfigured:  strings.TrimSpace(botToken) != "",
		TelegramBotTokenMasked: model.MaskToken(botToken),
		TelegramBotUsername:    botUser,
		TelegramNotifyChatID:   notifyChatID,
		TelegramNotifyThreadID: notifyThreadID,
		TelegramBackupEnabled:  backupEnabled,
		TelegramBackupDays:     backupDays,
		TelegramBackupTime:     backupTime,
		TelegramBackupSlots:    backupSlots,
		TelegramBackupState:    backupState,
		DeadlineNotifyDays:     notifyDays,
		DBSizeBytes:            dbSize,
		LastBackupAt:           lastBackup,
		TelegramLink:           linkInfo,
	}, nil
}

func (s *Service) Update(ctx context.Context, userID int64, input UpdateSettingsInput) (*AppSettingsView, error) {
	if input.Currency != nil && strings.TrimSpace(*input.Currency) != "" {
		cur := strings.ToUpper(strings.TrimSpace(*input.Currency))
		if !isValidCurrencyCode(cur) {
			return nil, model.NewValidationError("недопустимый код валюты (2–8 латинских букв)")
		}
		if err := s.SetAppSetting(ctx, KeyCurrency, cur); err != nil {
			return nil, err
		}
	}
	if input.DefaultTheme != nil {
		t := strings.TrimSpace(*input.DefaultTheme)
		if t != "light" && t != "dark" && t != "auto" {
			return nil, model.NewValidationError("недопустимая тема")
		}
		if err := s.SetAppSetting(ctx, KeyDefaultTheme, t); err != nil {
			return nil, err
		}
	}
	if input.CalendarCountry != nil {
		cc, err := model.NormalizeCalendarCountry(*input.CalendarCountry)
		if err != nil {
			return nil, err
		}
		prev, _ := s.GetAppSetting(ctx, KeyCalendarCountry, "")
		if err := s.SetAppSetting(ctx, KeyCalendarCountry, cc); err != nil {
			return nil, err
		}
		if strings.ToLower(strings.TrimSpace(prev)) != cc {
			_, _ = s.conn.ExecContext(ctx, `DELETE FROM production_calendar_cache`)
		}
	}
	if input.TelegramBotToken != nil {
		if err := s.SetAppSetting(ctx, KeyTelegramBotToken, strings.TrimSpace(*input.TelegramBotToken)); err != nil {
			return nil, err
		}
	}
	if input.TelegramBotUsername != nil {
		if err := s.SetAppSetting(ctx, KeyTelegramBotUsername, strings.TrimPrefix(strings.TrimSpace(*input.TelegramBotUsername), "@")); err != nil {
			return nil, err
		}
	}
	if input.TelegramNotifyChatID != nil {
		chatStr := strings.TrimSpace(*input.TelegramNotifyChatID)
		if chatStr != "" {
			cid, err := strconv.ParseInt(chatStr, 10, 64)
			if err != nil || cid == 0 {
				return nil, model.NewValidationError("некорректный ID чата/группы (укажите число, например -1001234567890)")
			}
			chatStr = strconv.FormatInt(cid, 10)
		}
		if err := s.SetAppSetting(ctx, KeyTelegramNotifyChatID, chatStr); err != nil {
			return nil, err
		}
	}
	if input.TelegramNotifyThreadID != nil {
		threadStr := strings.TrimSpace(*input.TelegramNotifyThreadID)
		if threadStr != "" {
			tid, err := strconv.ParseInt(threadStr, 10, 64)
			if err != nil || tid <= 0 {
				return nil, model.NewValidationError("некорректный ID топика (укажите положительное число, например 42)")
			}
			threadStr = strconv.FormatInt(tid, 10)
		}
		if err := s.SetAppSetting(ctx, KeyTelegramNotifyThreadID, threadStr); err != nil {
			return nil, err
		}
	}
	if input.TelegramBackupEnabled != nil {
		val := "false"
		if *input.TelegramBackupEnabled {
			val = "true"
		}
		if err := s.SetAppSetting(ctx, KeyTelegramBackupEnabled, val); err != nil {
			return nil, err
		}
	}
	if input.TelegramBackupDays != nil {
		if len(input.TelegramBackupDays) == 0 {
			return nil, model.NewValidationError("выберите хотя бы один день недели для отправки бэкапа")
		}
		cleanDays := normalizeBackupDays(input.TelegramBackupDays)
		if len(cleanDays) == 0 {
			return nil, model.NewValidationError("некорректные дни недели (допустимо 1..7)")
		}
		if err := s.SetAppSetting(ctx, KeyTelegramBackupDays, formatBackupDays(cleanDays)); err != nil {
			return nil, err
		}
	}
	if input.TelegramBackupTime != nil {
		cleanTime, err := validateBackupTime(*input.TelegramBackupTime)
		if err != nil {
			return nil, err
		}
		if err := s.SetAppSetting(ctx, KeyTelegramBackupTime, cleanTime); err != nil {
			return nil, err
		}
	}
	if input.TelegramBackupSlots != nil {
		if *input.TelegramBackupSlots < 1 || *input.TelegramBackupSlots > 10 {
			return nil, model.NewValidationError("количество слотов должно быть от 1 до 10")
		}
		if err := s.SetAppSetting(ctx, KeyTelegramBackupSlots, strconv.Itoa(*input.TelegramBackupSlots)); err != nil {
			return nil, err
		}
	}
	if input.DeadlineNotifyDays != nil {
		raw := strings.TrimSpace(*input.DeadlineNotifyDays)
		days, err := strconv.Atoi(raw)
		if err != nil || days < 0 || days > 365 {
			return nil, model.NewValidationError("количество дней уведомления должно быть целым числом от 0 до 365")
		}
		if err := s.SetAppSetting(ctx, KeyDeadlineNotifyDays, strconv.Itoa(days)); err != nil {
			return nil, err
		}
	}
	if input.NotificationsEnable != nil {
		n := 0
		if *input.NotificationsEnable {
			n = 1
		}
		_, _ = s.conn.ExecContext(ctx, `UPDATE telegram_links SET notifications_enabled = ? WHERE user_id = ?`, n, userID)
	}
	return s.GetView(ctx, userID)
}

func (s *Service) GetTelegramLink(ctx context.Context, userID int64) (TelegramLinkInfo, error) {
	var info TelegramLinkInfo
	var tgUserID sql.NullInt64
	var activeProfID sql.NullInt64
	var tgUser, linkCode, linkExp, linkedAt, profName sql.NullString
	var notifInt int
	err := s.conn.QueryRowContext(ctx, `
		SELECT tl.telegram_user_id, tl.telegram_username, tl.active_profile_id,
		       wp.name, tl.link_code, tl.link_code_expires_at, tl.notifications_enabled, tl.linked_at
		FROM telegram_links tl
		LEFT JOIN work_profiles wp ON wp.id = tl.active_profile_id
		WHERE tl.user_id = ?
	`, userID).Scan(&tgUserID, &tgUser, &activeProfID, &profName, &linkCode, &linkExp, &notifInt, &linkedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return TelegramLinkInfo{NotificationsEnabled: true}, nil
	}
	if err != nil {
		return TelegramLinkInfo{}, fmt.Errorf("get telegram link: %w", err)
	}
	info.NotificationsEnabled = notifInt != 0
	if tgUserID.Valid && tgUserID.Int64 != 0 {
		info.Linked = true
		info.TelegramUserID = tgUserID.Int64
		info.TelegramUsername = tgUser.String
		info.LinkedAt = linkedAt.String
	}
	if activeProfID.Valid {
		info.ActiveProfileID = &activeProfID.Int64
		info.ActiveProfileName = profName.String
	}
	if linkCode.Valid {
		info.LinkCode = linkCode.String
		info.LinkCodeExpiresAt = linkExp.String
	}
	return info, nil
}

func (s *Service) GenerateTelegramLinkCode(ctx context.Context, userID int64) (TelegramLinkInfo, error) {
	raw := make([]byte, 4)
	if _, err := rand.Read(raw); err != nil {
		return TelegramLinkInfo{}, err
	}
	code := strings.ToUpper(hex.EncodeToString(raw))
	expiresAt := time.Now().UTC().Add(15 * time.Minute).Format(time.RFC3339)

	if _, err := s.conn.ExecContext(ctx, `
		INSERT INTO telegram_links (user_id, link_code, link_code_expires_at, notifications_enabled)
		VALUES (?, ?, ?, 1)
		ON CONFLICT(user_id) DO UPDATE SET
			link_code = excluded.link_code,
			link_code_expires_at = excluded.link_code_expires_at
	`, userID, code, expiresAt); err != nil {
		return TelegramLinkInfo{}, fmt.Errorf("store link code: %w", err)
	}
	return s.GetTelegramLink(ctx, userID)
}

func (s *Service) UnlinkTelegram(ctx context.Context, userID int64) error {
	_, err := s.conn.ExecContext(ctx, `DELETE FROM telegram_links WHERE user_id = ?`, userID)
	return err
}

func (s *Service) ExportCSV(ctx context.Context, userID int64, yearMonth string, profileID *int64) ([]byte, string, error) {
	startDate, endDate, ym, err := model.MonthBounds(yearMonth)
	if err != nil {
		return nil, "", err
	}

	var where []string
	var args []any
	where = append(where, "wp.user_id = ?", "we.work_date >= ?", "we.work_date <= ?")
	args = append(args, userID, startDate, endDate)
	if profileID != nil && *profileID > 0 {
		where = append(where, "we.profile_id = ?")
		args = append(args, *profileID)
	}

	rows, err := s.conn.QueryContext(ctx, fmt.Sprintf(`
		SELECT we.work_date, wp.name, COALESCE(o.title, ''), we.work_type_name,
		       we.object_location, we.quantity, we.unit, we.unit_price_cents, we.total_cents,
		       CASE WHEN we.currency <> '' THEN we.currency ELSE COALESCE(json_extract(ps.payment_rules_json, '$.currency'), 'BYN') END,
		       we.comment
		FROM work_entries we
		JOIN work_profiles wp ON wp.id = we.profile_id
		LEFT JOIN profile_settings ps ON ps.profile_id = wp.id
		LEFT JOIN orders o ON o.id = we.order_id
		WHERE %s
		ORDER BY we.work_date ASC, we.id ASC
	`, strings.Join(where, " AND ")), args...)
	if err != nil {
		return nil, "", fmt.Errorf("export csv query: %w", err)
	}
	defer rows.Close()

	var buf bytes.Buffer
	// UTF-8 BOM for clean Cyrillic display in Excel.
	buf.Write([]byte{0xEF, 0xBB, 0xBF})
	w := csv.NewWriter(&buf)
	w.Comma = ';'
	_ = w.Write([]string{"Дата", "Профиль", "Заказ", "Вид работы", "Объект", "Количество", "Ед.", "Тариф", "Сумма", "Валюта", "Комментарий"})

	for rows.Next() {
		var workDate, profName, orderTitle, wtName, objLoc, unit, currency, comment string
		var qty float64
		var priceCents, totalCents int64
		if err := rows.Scan(&workDate, &profName, &orderTitle, &wtName, &objLoc, &qty, &unit, &priceCents, &totalCents, &currency, &comment); err != nil {
			return nil, "", err
		}
		_ = w.Write([]string{
			sanitizeCSVCell(workDate),
			sanitizeCSVCell(profName),
			sanitizeCSVCell(orderTitle),
			sanitizeCSVCell(wtName),
			sanitizeCSVCell(objLoc),
			fmt.Sprintf("%.2f", qty),
			sanitizeCSVCell(unit),
			fmt.Sprintf("%.2f", model.CentsToFloat(priceCents)),
			fmt.Sprintf("%.2f", model.CentsToFloat(totalCents)),
			sanitizeCSVCell(currency),
			sanitizeCSVCell(comment),
		})
	}
	if err := rows.Err(); err != nil {
		return nil, "", err
	}
	w.Flush()
	if err := w.Error(); err != nil {
		return nil, "", err
	}

	filename := fmt.Sprintf("obol-works-%s.csv", ym)
	return buf.Bytes(), filename, nil
}

// sanitizeCSVCell prevents CSV formula injection when opened in spreadsheet apps.
func sanitizeCSVCell(s string) string {
	if s == "" {
		return s
	}
	switch s[0] {
	case '=', '+', '-', '@', '\t', '\r':
		return "'" + s
	default:
		return s
	}
}

func (s *Service) CreateBackupFile(ctx context.Context) (string, error) {
	tmpFile, err := os.CreateTemp("", "obol-backup-*.sqlite")
	if err != nil {
		return "", fmt.Errorf("create temp backup file: %w", err)
	}
	backupPath := tmpFile.Name()
	_ = tmpFile.Close()
	_ = os.Remove(backupPath)

	if err := db.VacuumInto(ctx, s.conn, backupPath); err != nil {
		_ = os.Remove(backupPath)
		return "", err
	}
	_ = s.SetAppSetting(ctx, KeyLastBackupAt, time.Now().UTC().Format(time.RFC3339))
	return backupPath, nil
}

type BackupItem struct {
	Name      string `json:"name"`
	SizeBytes int64  `json:"size_bytes"`
	CreatedAt string `json:"created_at"`
}

func (s *Service) BackupDir() string {
	if s.dbPath == "" || s.dbPath == ":memory:" {
		return ""
	}
	return filepath.Join(filepath.Dir(s.dbPath), "backups")
}

// RunAutoBackup creates a rotated SQLite snapshot in <db_dir>/backups/ and retains up to retentionCount files.
func (s *Service) RunAutoBackup(ctx context.Context, retentionCount int) (string, error) {
	dir := s.BackupDir()
	if dir == "" {
		return "", nil
	}
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return "", fmt.Errorf("create backup dir: %w", err)
	}
	name := "obol-auto-" + time.Now().UTC().Format("20060102-150405") + ".sqlite"
	dest := filepath.Join(dir, name)
	if err := db.VacuumInto(ctx, s.conn, dest); err != nil {
		return "", err
	}
	_ = s.SetAppSetting(ctx, KeyLastBackupAt, time.Now().UTC().Format(time.RFC3339))

	if retentionCount > 0 {
		entries, err := os.ReadDir(dir)
		if err == nil {
			var names []string
			for _, e := range entries {
				if !e.IsDir() && strings.HasSuffix(e.Name(), ".sqlite") {
					names = append(names, e.Name())
				}
			}
			sort.Strings(names)
			if len(names) > retentionCount {
				for _, old := range names[:len(names)-retentionCount] {
					_ = os.Remove(filepath.Join(dir, old))
				}
			}
		}
	}
	return dest, nil
}

func (s *Service) ListBackups() ([]BackupItem, error) {
	dir := s.BackupDir()
	items := []BackupItem{}
	if dir == "" {
		return items, nil
	}
	entries, err := os.ReadDir(dir)
	if errors.Is(err, os.ErrNotExist) {
		return items, nil
	}
	if err != nil {
		return nil, err
	}
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".sqlite") {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		items = append(items, BackupItem{
			Name:      e.Name(),
			SizeBytes: info.Size(),
			CreatedAt: info.ModTime().UTC().Format(time.RFC3339),
		})
	}
	sort.Slice(items, func(i, j int) bool { return items[i].Name > items[j].Name })
	return items, nil
}

// SeedDemoData creates 3 clean starter work profile templates when requested during initial setup,
// without populating fake orders, work entries, salaries, or accruals.
func SeedDemoData(ctx context.Context, _ *sql.DB, profilesSvc *profiles.Service, userID int64) error {
	existing, err := profilesSvc.List(ctx, userID, true)
	if err != nil {
		return err
	}
	if len(existing) > 0 {
		return nil
	}

	// 1. Монтажные работы
	montageCfg := profiles.DefaultSettings()
	montageCfg.PaymentRules = profiles.PaymentRules{HasFixedSalary: true, Currency: "BYN", RateMode: "mixed"}
	montageCfg.CustomOrderFields = []profiles.CustomOrderField{
		{Key: "address", Label: "Адрес объекта", Type: "text", Required: false},
	}
	if _, err := profilesSvc.Create(ctx, userID, profiles.UpsertInput{
		Name:         "Монтажные работы",
		Description:  "Учёт работ, выезды, тарифы за операции и оклад",
		ActivityType: "Монтаж и сервис",
		SortOrder:    1,
		Settings:     &montageCfg,
	}); err != nil {
		return err
	}

	// 2. IT-разработка
	itCfg := profiles.DefaultSettings()
	itCfg.AccountingModel.TrackTripsObjects = false
	itCfg.PaymentRules = profiles.PaymentRules{HasFixedSalary: true, Currency: "BYN", RateMode: "hourly"}
	itCfg.CustomOrderFields = []profiles.CustomOrderField{
		{Key: "repo", Label: "Репозиторий / ссылка", Type: "text", Required: false},
	}
	if _, err := profilesSvc.Create(ctx, userID, profiles.UpsertInput{
		Name:         "IT-разработка",
		Description:  "Заказы, клиенты, дедлайны и почасовой учёт",
		ActivityType: "Разработка ПО",
		SortOrder:    2,
		Settings:     &itCfg,
	}); err != nil {
		return err
	}

	// 3. Подработка
	sideCfg := profiles.DefaultSettings()
	sideCfg.EnabledSections.Accruals = false
	sideCfg.AccountingModel.TrackTripsObjects = false
	sideCfg.AccountingModel.FixedPaymentMode = true
	sideCfg.PaymentRules = profiles.PaymentRules{HasFixedSalary: false, Currency: "BYN", RateMode: "fixed"}
	if _, err := profilesSvc.Create(ctx, userID, profiles.UpsertInput{
		Name:         "Подработка",
		Description:  "Заявки с фиксированной оплатой и сроками",
		ActivityType: "Разовые заявки",
		SortOrder:    3,
		Settings:     &sideCfg,
	}); err != nil {
		return err
	}

	return nil
}

func (s *Service) GetTelegramBackupConfig(ctx context.Context) (bool, []int, string, int, TelegramBackupState) {
	enabledStr, _ := s.GetAppSetting(ctx, KeyTelegramBackupEnabled, "false")
	enabled := strings.EqualFold(strings.TrimSpace(enabledStr), "true") || strings.TrimSpace(enabledStr) == "1"

	daysStr, _ := s.GetAppSetting(ctx, KeyTelegramBackupDays, "1,3,5")
	days := ParseBackupDays(daysStr)

	backupTime, _ := s.GetAppSetting(ctx, KeyTelegramBackupTime, "21:00")
	if cleanTime, err := validateBackupTime(backupTime); err == nil {
		backupTime = cleanTime
	} else {
		backupTime = "21:00"
	}

	slotsStr, _ := s.GetAppSetting(ctx, KeyTelegramBackupSlots, "3")
	slots, err := strconv.Atoi(strings.TrimSpace(slotsStr))
	if err != nil || slots < 1 || slots > 10 {
		slots = 3
	}

	stateStr, _ := s.GetAppSetting(ctx, KeyTelegramBackupState, "")
	st := ParseBackupState(stateStr, slots)
	return enabled, days, backupTime, slots, st
}

func (s *Service) SaveTelegramBackupState(ctx context.Context, st TelegramBackupState) error {
	b, err := json.Marshal(st)
	if err != nil {
		return err
	}
	return s.SetAppSetting(ctx, KeyTelegramBackupState, string(b))
}

func ParseBackupDays(raw string) []int {
	parts := strings.Split(strings.TrimSpace(raw), ",")
	var parsed []int
	for _, p := range parts {
		v, err := strconv.Atoi(strings.TrimSpace(p))
		if err == nil && v >= 1 && v <= 7 {
			parsed = append(parsed, v)
		}
	}
	clean := normalizeBackupDays(parsed)
	if len(clean) == 0 {
		return []int{1, 3, 5}
	}
	return clean
}

func normalizeBackupDays(days []int) []int {
	seen := map[int]bool{}
	var out []int
	for _, d := range days {
		if d >= 1 && d <= 7 && !seen[d] {
			seen[d] = true
			out = append(out, d)
		}
	}
	sort.Ints(out)
	return out
}

func formatBackupDays(days []int) string {
	parts := make([]string, 0, len(days))
	for _, d := range days {
		parts = append(parts, strconv.Itoa(d))
	}
	return strings.Join(parts, ",")
}

func validateBackupTime(raw string) (string, error) {
	s := strings.TrimSpace(raw)
	parts := strings.Split(s, ":")
	if len(parts) != 2 {
		return "", model.NewValidationError("некорректное время (используйте формат ЧЧ:ММ)")
	}
	h, err1 := strconv.Atoi(parts[0])
	m, err2 := strconv.Atoi(parts[1])
	if err1 != nil || err2 != nil || h < 0 || h > 23 || m < 0 || m > 59 {
		return "", model.NewValidationError("некорректное время (часы 00..23, минуты 00..59)")
	}
	return fmt.Sprintf("%02d:%02d", h, m), nil
}

func ParseBackupState(raw string, slots int) TelegramBackupState {
	if slots < 1 {
		slots = 3
	}
	var st TelegramBackupState
	if strings.TrimSpace(raw) != "" {
		_ = json.Unmarshal([]byte(raw), &st)
	}
	if len(st.MessageIDs) < slots {
		padded := make([]int64, slots)
		copy(padded, st.MessageIDs)
		st.MessageIDs = padded
	} else if len(st.MessageIDs) > slots {
		st.MessageIDs = st.MessageIDs[:slots]
	}
	if st.NextSlot < 0 || st.NextSlot >= slots {
		st.NextSlot = 0
	}
	return st
}

// SanitizeBackupFile removes sensitive runtime credentials (Telegram bot token
// and active session hashes) from a temporary SQLite backup copy before sharing
// it externally (for example, sending to Telegram), then VACUUMs the copy so
// deleted values do not remain in free pages.
func SanitizeBackupFile(ctx context.Context, backupPath string) error {
	dsn := fmt.Sprintf("file:%s?_busy_timeout=5000", backupPath)
	copyDB, err := sql.Open("sqlite", dsn)
	if err != nil {
		return fmt.Errorf("open backup copy: %w", err)
	}
	defer func() { _ = copyDB.Close() }()
	copyDB.SetMaxOpenConns(1)

	if _, err := copyDB.ExecContext(ctx, `DELETE FROM app_settings WHERE key = ?`, KeyTelegramBotToken); err != nil {
		return fmt.Errorf("strip bot token from backup: %w", err)
	}
	if _, err := copyDB.ExecContext(ctx, `DELETE FROM sessions`); err != nil {
		return fmt.Errorf("strip sessions from backup: %w", err)
	}
	if _, err := copyDB.ExecContext(ctx, `VACUUM`); err != nil {
		return fmt.Errorf("vacuum sanitized backup: %w", err)
	}
	return nil
}

func isValidCurrencyCode(code string) bool {
	if len(code) < 2 || len(code) > 8 {
		return false
	}
	for i := 0; i < len(code); i++ {
		if code[i] < 'A' || code[i] > 'Z' {
			return false
		}
	}
	return true
}
