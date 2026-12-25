package httpapi

import (
	"database/sql"
	"fmt"
	"io"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/avpdev/obol/internal/auth"
	"github.com/avpdev/obol/internal/model"
	"github.com/avpdev/obol/internal/settings"
)

func (s *Server) handleGetSettings(w http.ResponseWriter, r *http.Request, user *auth.User) {
	view, err := s.settings.GetView(r.Context(), user.ID)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, view)
}

func (s *Server) handleUpdateSettings(w http.ResponseWriter, r *http.Request, user *auth.User) {
	var input settings.UpdateSettingsInput
	if err := decodeJSON(r, &input); err != nil {
		writeError(w, err)
		return
	}
	if input.TelegramBotToken != nil && strings.TrimSpace(*input.TelegramBotToken) != "" && s.tgReloader != nil {
		username, err := s.tgReloader.ValidateToken(r.Context(), strings.TrimSpace(*input.TelegramBotToken))
		if err != nil {
			writeError(w, model.NewValidationError("не удалось проверить токен Telegram-бота: "+err.Error()))
			return
		}
		if username != "" {
			input.TelegramBotUsername = &username
		}
	}
	view, err := s.settings.Update(r.Context(), user.ID, input)
	if err != nil {
		writeError(w, err)
		return
	}
	if input.CalendarCountry != nil && s.accruals != nil {
		s.accruals.InvalidateCalendarCache()
	}
	if input.TelegramBotToken != nil && s.tgReloader != nil {
		s.tgReloader.StartOrReload(s.appCtx, *input.TelegramBotToken)
	}
	writeJSON(w, http.StatusOK, view)
}

func (s *Server) handleGenerateLinkCode(w http.ResponseWriter, r *http.Request, user *auth.User) {
	info, err := s.settings.GenerateTelegramLinkCode(r.Context(), user.ID)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, info)
}

func (s *Server) handleUnlinkTelegram(w http.ResponseWriter, r *http.Request, user *auth.User) {
	if err := s.settings.UnlinkTelegram(r.Context(), user.ID); err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleTestTelegram(w http.ResponseWriter, r *http.Request, _ *auth.User) {
	var body struct {
		ChatID   string `json:"chat_id"`
		ThreadID string `json:"thread_id"`
	}
	if r.Body != nil {
		_ = decodeJSON(r, &body)
	}

	chatStr := strings.TrimSpace(body.ChatID)
	if chatStr == "" {
		chatStr, _ = s.settings.GetAppSetting(r.Context(), settings.KeyTelegramNotifyChatID, "")
	}
	chatID, err := strconv.ParseInt(strings.TrimSpace(chatStr), 10, 64)
	if err != nil || chatID == 0 {
		writeError(w, model.NewValidationError("укажите корректный ID чата или группы Telegram"))
		return
	}

	threadStr := strings.TrimSpace(body.ThreadID)
	if threadStr == "" && strings.TrimSpace(body.ChatID) == "" {
		threadStr, _ = s.settings.GetAppSetting(r.Context(), settings.KeyTelegramNotifyThreadID, "")
	}
	var threadID int64
	if threadStr != "" {
		threadID, err = strconv.ParseInt(threadStr, 10, 64)
		if err != nil || threadID <= 0 {
			writeError(w, model.NewValidationError("некорректный ID топика Telegram"))
			return
		}
	}

	token, _ := s.settings.GetAppSetting(r.Context(), settings.KeyTelegramBotToken, os.Getenv("TELEGRAM_BOT_TOKEN"))
	token = strings.TrimSpace(token)
	if token == "" || s.tgReloader == nil {
		writeError(w, model.NewValidationError("сначала сохраните токен Telegram-бота"))
		return
	}

	msg := "✅ Тестовое уведомление Obol: доставка в выбранный чат настроена."
	if threadID > 0 {
		msg = fmt.Sprintf("✅ Тестовое уведомление Obol: группа %d, топик #%d подключены.", chatID, threadID)
	}
	if err := s.tgReloader.SendTestNotification(r.Context(), token, chatID, threadID, msg); err != nil {
		writeError(w, model.NewValidationError("не удалось отправить сообщение в Telegram: "+err.Error()))
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleTelegramBackupNow(w http.ResponseWriter, r *http.Request, user *auth.User) {
	var body struct {
		ChatID   string `json:"chat_id"`
		ThreadID string `json:"thread_id"`
		Slots    int    `json:"slots"`
	}
	if r.Body != nil {
		_ = decodeJSON(r, &body)
	}

	chatStr := strings.TrimSpace(body.ChatID)
	threadStr := strings.TrimSpace(body.ThreadID)
	if chatStr == "" {
		chatStr, _ = s.settings.GetAppSetting(r.Context(), settings.KeyTelegramNotifyChatID, "")
		if threadStr == "" {
			threadStr, _ = s.settings.GetAppSetting(r.Context(), settings.KeyTelegramNotifyThreadID, "")
		}
	}
	var chatID int64
	if chatStr != "" {
		var err error
		chatID, err = strconv.ParseInt(chatStr, 10, 64)
		if err != nil || chatID == 0 {
			writeError(w, model.NewValidationError("некорректный ID чата/группы Telegram"))
			return
		}
	} else {
		var linkedChat sql.NullInt64
		_ = s.db.QueryRowContext(r.Context(), `SELECT telegram_chat_id FROM telegram_links WHERE user_id = ?`, user.ID).Scan(&linkedChat)
		if linkedChat.Valid && linkedChat.Int64 != 0 {
			chatID = linkedChat.Int64
			linkThreadStr, _ := s.settings.GetAppSetting(r.Context(), settings.KeyTelegramLinkThreadID, "")
			if linkThreadStr != "" && threadStr == "" {
				threadStr = linkThreadStr
			}
		}
	}
	if chatID == 0 {
		writeError(w, model.NewValidationError("укажите ID группы/чата или привяжите Telegram для отправки бэкапа"))
		return
	}

	var threadID int64
	if threadStr != "" {
		var err error
		threadID, err = strconv.ParseInt(threadStr, 10, 64)
		if err != nil || threadID < 0 {
			writeError(w, model.NewValidationError("некорректный ID топика Telegram"))
			return
		}
	}

	token, _ := s.settings.GetAppSetting(r.Context(), settings.KeyTelegramBotToken, os.Getenv("TELEGRAM_BOT_TOKEN"))
	token = strings.TrimSpace(token)
	if token == "" || s.tgReloader == nil {
		writeError(w, model.NewValidationError("сначала сохраните токен Telegram-бота"))
		return
	}

	_, _, _, cfgSlots, _ := s.settings.GetTelegramBackupConfig(r.Context())
	slots := body.Slots
	if slots <= 0 {
		slots = cfgSlots
	}
	if slots < 1 || slots > 10 {
		writeError(w, model.NewValidationError("количество слотов должно быть от 1 до 10"))
		return
	}

	if _, err := s.tgReloader.SendBackupNow(r.Context(), token, chatID, threadID, slots); err != nil {
		writeError(w, model.NewValidationError("не удалось отправить бэкап в Telegram: "+err.Error()))
		return
	}
	view, err := s.settings.GetView(r.Context(), user.ID)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, view)
}

func (s *Server) handleExportCSV(w http.ResponseWriter, r *http.Request, user *auth.User) {
	q := r.URL.Query()
	var (
		data     []byte
		filename string
		err      error
	)
	if q.Get("from") != "" || q.Get("to") != "" {
		data, filename, err = s.settings.ExportCSVRange(r.Context(), user.ID, q.Get("from"), q.Get("to"), q.Get("month"), parseQueryInt64Opt(r, "profile_id"))
	} else {
		data, filename, err = s.settings.ExportCSV(r.Context(), user.ID, q.Get("month"), parseQueryInt64Opt(r, "profile_id"))
	}
	if err != nil {
		writeError(w, err)
		return
	}
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="`+filename+`"`)
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
}

func (s *Server) handleExportReport(w http.ResponseWriter, r *http.Request, user *auth.User) {
	q := r.URL.Query()
	format := strings.ToLower(strings.TrimSpace(q.Get("format")))
	if format == "" {
		format = "html"
	}
	showMoney := true
	if v := strings.ToLower(strings.TrimSpace(q.Get("show_money"))); v == "false" || v == "0" {
		showMoney = false
	}
	filter := settings.WorksExportFilter{
		FromDate:  q.Get("from"),
		ToDate:    q.Get("to"),
		Month:     q.Get("month"),
		ProfileID: parseQueryInt64Opt(r, "profile_id"),
		ShowMoney: showMoney,
	}

	var (
		data        []byte
		filename    string
		contentType string
		err         error
	)
	switch format {
	case "html":
		data, filename, err = s.settings.ExportReportHTML(r.Context(), user.ID, filter)
		contentType = "text/html; charset=utf-8"
		// Report is strictly static; disallow scripts even when opened inline in a browser.
		w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; base-uri 'none'; form-action 'none'")
	case "text", "txt":
		data, filename, err = s.settings.ExportReportText(r.Context(), user.ID, filter)
		contentType = "text/plain; charset=utf-8"
	default:
		writeError(w, model.NewValidationError("неподдерживаемый формат выгрузки (допустимо: html, text)"))
		return
	}
	if err != nil {
		writeError(w, err)
		return
	}

	disposition := "attachment"
	if q.Get("inline") == "true" || q.Get("inline") == "1" {
		disposition = "inline"
	}
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Content-Disposition", disposition+`; filename="`+filename+`"`)
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
}

func (s *Server) handleBackupSQLite(w http.ResponseWriter, r *http.Request, _ *auth.User) {
	backupPath, err := s.settings.CreateBackupFile(r.Context())
	if err != nil {
		writeError(w, err)
		return
	}
	defer func() { _ = os.Remove(backupPath) }()

	f, err := os.Open(backupPath)
	if err != nil {
		writeError(w, err)
		return
	}
	defer f.Close()

	filename := "obol-backup-" + time.Now().Format("20060102-150405") + ".sqlite"
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Disposition", `attachment; filename="`+filename+`"`)
	w.WriteHeader(http.StatusOK)
	_, _ = io.Copy(w, f)
}

func (s *Server) handleListBackups(w http.ResponseWriter, _ *http.Request, _ *auth.User) {
	items, err := s.settings.ListBackups()
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, items)
}

func (s *Server) handleRunBackup(w http.ResponseWriter, r *http.Request, _ *auth.User) {
	if _, err := s.settings.RunAutoBackup(r.Context(), 7); err != nil {
		writeError(w, err)
		return
	}
	items, err := s.settings.ListBackups()
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, items)
}
