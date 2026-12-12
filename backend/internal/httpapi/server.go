package httpapi

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/avpdev/obol/internal/accruals"
	"github.com/avpdev/obol/internal/analytics"
	"github.com/avpdev/obol/internal/auth"
	"github.com/avpdev/obol/internal/catalog"
	"github.com/avpdev/obol/internal/model"
	"github.com/avpdev/obol/internal/orders"
	"github.com/avpdev/obol/internal/profiles"
	"github.com/avpdev/obol/internal/settings"
	"github.com/avpdev/obol/internal/timesheet"
)

const sessionCookieName = "obol_session"

type ctxKey string

const internalUserCtxKey ctxKey = "obol_internal_user"

type TelegramReloader interface {
	StartOrReload(ctx context.Context, token string)
	ValidateToken(ctx context.Context, token string) (string, error)
	SendTestNotification(ctx context.Context, token string, chatID, threadID int64, text string) error
	SendBackupNow(ctx context.Context, token string, chatID, threadID int64, slots int) (settings.TelegramBackupState, error)
}

type Server struct {
	db         *sql.DB
	auth       *auth.Service
	profiles   *profiles.Service
	catalog    *catalog.Service
	orders     *orders.Service
	timesheet  *timesheet.Service
	accruals   *accruals.Service
	analytics  *analytics.Service
	settings   *settings.Service
	tgReloader TelegramReloader
	appCtx     context.Context
	staticFS     fs.FS
	handler      http.Handler
	loginLimiter *loginRateLimiter
}

func NewServer(
	appCtx context.Context,
	db *sql.DB,
	authSvc *auth.Service,
	profilesSvc *profiles.Service,
	catalogSvc *catalog.Service,
	ordersSvc *orders.Service,
	timesheetSvc *timesheet.Service,
	accrualsSvc *accruals.Service,
	analyticsSvc *analytics.Service,
	settingsSvc *settings.Service,
	tgReloader TelegramReloader,
	staticFS fs.FS,
) *Server {
	return &Server{
		db:         db,
		auth:       authSvc,
		profiles:   profilesSvc,
		catalog:    catalogSvc,
		orders:     ordersSvc,
		timesheet:  timesheetSvc,
		accruals:   accrualsSvc,
		analytics:  analyticsSvc,
		settings:   settingsSvc,
		tgReloader: tgReloader,
		appCtx:       appCtx,
		staticFS:     staticFS,
		loginLimiter: newLoginRateLimiter(8, time.Minute),
	}
}

func (s *Server) SetTelegramReloader(r TelegramReloader) {
	s.tgReloader = r
}

func (s *Server) Handler() http.Handler {
	if s.handler != nil {
		return s.handler
	}
	mux := http.NewServeMux()

	mux.HandleFunc("GET /api/health", s.handleHealth)
	mux.HandleFunc("GET /api/auth/status", s.handleAuthStatus)
	mux.HandleFunc("POST /api/auth/setup", s.handleAuthSetup)
	mux.HandleFunc("POST /api/auth/login", s.handleAuthLogin)
	mux.HandleFunc("POST /api/auth/logout", s.handleAuthLogout)

	mux.HandleFunc("PATCH /api/auth/credentials", s.requireAuth(s.handleUpdateCredentials))

	mux.HandleFunc("GET /api/profiles", s.requireAuth(s.handleListProfiles))
	mux.HandleFunc("POST /api/profiles", s.requireAuth(s.handleCreateProfile))
	mux.HandleFunc("GET /api/profiles/{id}", s.requireAuth(s.handleGetProfile))
	mux.HandleFunc("PUT /api/profiles/{id}", s.requireAuth(s.handleUpdateProfile))
	mux.HandleFunc("DELETE /api/profiles/{id}", s.requireAuth(s.handleDeleteProfile))

	mux.HandleFunc("GET /api/work-types", s.requireAuth(s.handleListWorkTypes))
	mux.HandleFunc("POST /api/work-types", s.requireAuth(s.handleCreateWorkType))
	mux.HandleFunc("PUT /api/work-types/{id}", s.requireAuth(s.handleUpdateWorkType))
	mux.HandleFunc("PATCH /api/work-types/{id}/active", s.requireAuth(s.handleToggleWorkType))

	mux.HandleFunc("GET /api/orders", s.requireAuth(s.handleListOrders))
	mux.HandleFunc("POST /api/orders", s.requireAuth(s.handleCreateOrder))
	mux.HandleFunc("GET /api/orders/{id}", s.requireAuth(s.handleGetOrder))
	mux.HandleFunc("PUT /api/orders/{id}", s.requireAuth(s.handleUpdateOrder))
	mux.HandleFunc("PATCH /api/orders/{id}/status", s.requireAuth(s.handleUpdateOrderStatus))
	mux.HandleFunc("PATCH /api/orders/{id}/paid", s.requireAuth(s.handleSetOrderPaid))
	mux.HandleFunc("DELETE /api/orders/{id}", s.requireAuth(s.handleDeleteOrder))
	mux.HandleFunc("GET /api/clients", s.requireAuth(s.handleListClients))

	mux.HandleFunc("GET /api/work-entries", s.requireAuth(s.handleListWorkEntries))
	mux.HandleFunc("POST /api/work-entries", s.requireAuth(s.handleCreateWorkEntry))
	mux.HandleFunc("PUT /api/work-entries/{id}", s.requireAuth(s.handleUpdateWorkEntry))
	mux.HandleFunc("PATCH /api/work-entries/{id}/paid", s.requireAuth(s.handleSetWorkEntryPaid))
	mux.HandleFunc("DELETE /api/work-entries/{id}", s.requireAuth(s.handleDeleteWorkEntry))

	mux.HandleFunc("GET /api/accruals", s.requireAuth(s.handleGetAccrualsOverview))
	mux.HandleFunc("POST /api/accruals", s.requireAuth(s.handleCreateAccrual))
	mux.HandleFunc("PATCH /api/accruals/{id}/paid", s.requireAuth(s.handleSetAccrualPaid))
	mux.HandleFunc("DELETE /api/accruals/{id}", s.requireAuth(s.handleDeleteAccrual))
	mux.HandleFunc("PUT /api/salary/settings", s.requireAuth(s.handleUpsertSalarySetting))
	mux.HandleFunc("PUT /api/salary/override", s.requireAuth(s.handleUpsertSalaryOverride))
	mux.HandleFunc("DELETE /api/salary/override", s.requireAuth(s.handleDeleteSalaryOverride))
	mux.HandleFunc("GET /api/accruals/calendar", s.requireAuth(s.handleGetAttendanceCalendar))
	mux.HandleFunc("PUT /api/accruals/calendar/day", s.requireAuth(s.handleSetDayStatus))
	mux.HandleFunc("POST /api/accruals/calendar/events", s.requireAuth(s.handleAddDayEvent))
	mux.HandleFunc("DELETE /api/accruals/calendar/events/{id}", s.requireAuth(s.handleDeleteDayEvent))
	mux.HandleFunc("POST /api/accruals/payouts/confirm", s.requireAuth(s.handleConfirmPayout))
	mux.HandleFunc("POST /api/accruals/payouts/reset", s.requireAuth(s.handleResetPayout))
	mux.HandleFunc("POST /api/periods/close", s.requireAuth(s.handleCloseMonth))
	mux.HandleFunc("DELETE /api/periods/close", s.requireAuth(s.handleReopenMonth))

	mux.HandleFunc("GET /api/analytics/dashboard", s.requireAuth(s.handleDashboard))

	mux.HandleFunc("GET /api/settings", s.requireAuth(s.handleGetSettings))
	mux.HandleFunc("PATCH /api/settings", s.requireAuth(s.handleUpdateSettings))
	mux.HandleFunc("POST /api/settings/telegram/link-code", s.requireAuth(s.handleGenerateLinkCode))
	mux.HandleFunc("POST /api/settings/telegram/test", s.requireAuth(s.handleTestTelegram))
	mux.HandleFunc("POST /api/settings/telegram/backup-now", s.requireAuth(s.handleTelegramBackupNow))
	mux.HandleFunc("DELETE /api/settings/telegram/link", s.requireAuth(s.handleUnlinkTelegram))
	mux.HandleFunc("GET /api/export/csv", s.requireAuth(s.handleExportCSV))
	mux.HandleFunc("GET /api/backup/sqlite", s.requireAuth(s.handleBackupSQLite))
	mux.HandleFunc("GET /api/backups", s.requireAuth(s.handleListBackups))
	mux.HandleFunc("POST /api/backups/run", s.requireAuth(s.handleRunBackup))

	if s.staticFS != nil {
		mux.Handle("/", s.spaHandler(s.staticFS))
	}

	s.handler = withSecurityHeaders(mux)
	return s.handler
}

// CallAsUser invokes the HTTP Backend API in-process on behalf of an authenticated user (used by Telegram bot).
func (s *Server) CallAsUser(ctx context.Context, userID int64, method, path string, body any, out any) error {
	var r io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return err
		}
		r = bytes.NewReader(b)
	}
	reqCtx := context.WithValue(ctx, internalUserCtxKey, &auth.User{ID: userID})
	req := httptest.NewRequest(method, path, r).WithContext(reqCtx)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	rec := httptest.NewRecorder()
	s.Handler().ServeHTTP(rec, req)

	if rec.Code >= 400 {
		var errEnv struct {
			Error struct {
				Message string `json:"message"`
			} `json:"error"`
		}
		_ = json.Unmarshal(rec.Body.Bytes(), &errEnv)
		msg := errEnv.Error.Message
		if msg == "" {
			msg = rec.Body.String()
		}
		if rec.Code == http.StatusConflict {
			return model.NewConflictError(msg)
		}
		return model.NewValidationError(msg)
	}
	if out != nil && rec.Body.Len() > 0 {
		return json.Unmarshal(rec.Body.Bytes(), out)
	}
	return nil
}

type authedHandler func(w http.ResponseWriter, r *http.Request, user *auth.User)

func (s *Server) requireAuth(next authedHandler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if internalUser, ok := r.Context().Value(internalUserCtxKey).(*auth.User); ok && internalUser != nil && internalUser.ID > 0 {
			next(w, r, internalUser)
			return
		}
		token := extractToken(r)
		user, err := s.auth.ValidateSession(r.Context(), token)
		if err != nil {
			writeError(w, err)
			return
		}
		next(w, r, user)
	}
}

func extractToken(r *http.Request) string {
	if c, err := r.Cookie(sessionCookieName); err == nil && c.Value != "" {
		return c.Value
	}
	authz := r.Header.Get("Authorization")
	if strings.HasPrefix(authz, "Bearer ") {
		return strings.TrimSpace(strings.TrimPrefix(authz, "Bearer "))
	}
	return ""
}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	if err := s.db.PingContext(r.Context()); err != nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]any{"ok": false})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleAuthStatus(w http.ResponseWriter, r *http.Request) {
	init, err := s.auth.IsInitialized(r.Context())
	if err != nil {
		writeError(w, err)
		return
	}
	st := auth.Status{Initialized: init, Authenticated: false}
	if init {
		if u, err := s.auth.ValidateSession(r.Context(), extractToken(r)); err == nil {
			st.Authenticated = true
			st.User = u
		}
	}
	writeJSON(w, http.StatusOK, st)
}

func (s *Server) handleAuthSetup(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Username string `json:"username"`
		Password string `json:"password"`
		SeedDemo bool   `json:"seed_demo"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeError(w, err)
		return
	}

	user, token, exp, err := s.auth.Setup(r.Context(), body.Username, body.Password)
	if err != nil {
		writeError(w, err)
		return
	}
	if body.SeedDemo {
		if err := settings.SeedDemoData(r.Context(), s.db, s.profiles, user.ID); err != nil {
			writeError(w, err)
			return
		}
	}

	setSessionCookie(w, r, token, exp)
	writeJSON(w, http.StatusCreated, map[string]any{"user": user})
}

func (s *Server) handleAuthLogin(w http.ResponseWriter, r *http.Request) {
	ip := clientIP(r)
	if s.loginLimiter != nil && !s.loginLimiter.Allow(ip) {
		writeJSON(w, http.StatusTooManyRequests, map[string]any{
			"error": map[string]string{"code": "rate_limited", "message": "слишком много попыток входа, попробуйте через минуту"},
		})
		return
	}
	var body struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeError(w, err)
		return
	}
	user, token, exp, err := s.auth.Login(r.Context(), body.Username, body.Password)
	if err != nil {
		if s.loginLimiter != nil && errors.Is(err, model.ErrUnauthorized) {
			s.loginLimiter.RecordFailure(ip)
		}
		writeError(w, err)
		return
	}
	if s.loginLimiter != nil {
		s.loginLimiter.Reset(ip)
	}
	setSessionCookie(w, r, token, exp)
	writeJSON(w, http.StatusOK, map[string]any{"user": user})
}

func (s *Server) handleAuthLogout(w http.ResponseWriter, r *http.Request) {
	_ = s.auth.Logout(r.Context(), extractToken(r))
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookieName,
		Value:    "",
		Path:     "/",
		MaxAge:   -1,
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
	})
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleUpdateCredentials(w http.ResponseWriter, r *http.Request, user *auth.User) {
	var body struct {
		CurrentPassword string `json:"current_password"`
		Username        string `json:"username"`
		NewPassword     string `json:"new_password"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeError(w, err)
		return
	}
	updated, err := s.auth.UpdateCredentials(r.Context(), user.ID, body.CurrentPassword, body.Username, body.NewPassword)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"user": updated})
}

func (s *Server) handleListProfiles(w http.ResponseWriter, r *http.Request, user *auth.User) {
	includeArchived := r.URL.Query().Get("include_archived") == "true"
	list, err := s.profiles.List(r.Context(), user.ID, includeArchived)
	if err != nil {
		writeError(w, err)
		return
	}
	if list == nil {
		list = []profiles.Profile{}
	}
	writeJSON(w, http.StatusOK, list)
}

func (s *Server) handleCreateProfile(w http.ResponseWriter, r *http.Request, user *auth.User) {
	var input profiles.UpsertInput
	if err := decodeJSON(r, &input); err != nil {
		writeError(w, err)
		return
	}
	p, err := s.profiles.Create(r.Context(), user.ID, input)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, p)
}

func (s *Server) handleGetProfile(w http.ResponseWriter, r *http.Request, user *auth.User) {
	id, err := parsePathID(r, "id")
	if err != nil {
		writeError(w, err)
		return
	}
	p, err := s.profiles.Get(r.Context(), user.ID, id)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, p)
}

func (s *Server) handleUpdateProfile(w http.ResponseWriter, r *http.Request, user *auth.User) {
	id, err := parsePathID(r, "id")
	if err != nil {
		writeError(w, err)
		return
	}
	var input profiles.UpsertInput
	if err := decodeJSON(r, &input); err != nil {
		writeError(w, err)
		return
	}
	p, err := s.profiles.Update(r.Context(), user.ID, id, input)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, p)
}

func (s *Server) handleDeleteProfile(w http.ResponseWriter, r *http.Request, user *auth.User) {
	id, err := parsePathID(r, "id")
	if err != nil {
		writeError(w, err)
		return
	}
	if err := s.profiles.Delete(r.Context(), user.ID, id); err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleListWorkTypes(w http.ResponseWriter, r *http.Request, user *auth.User) {
	pidPtr := parseQueryInt64Opt(r, "profile_id")
	var pid int64
	if pidPtr != nil {
		pid = *pidPtr
	}
	activeOnly := r.URL.Query().Get("active_only") == "true"
	list, err := s.catalog.List(r.Context(), user.ID, pid, activeOnly)
	if err != nil {
		writeError(w, err)
		return
	}
	if list == nil {
		list = []catalog.WorkType{}
	}
	writeJSON(w, http.StatusOK, list)
}

func (s *Server) handleCreateWorkType(w http.ResponseWriter, r *http.Request, user *auth.User) {
	var input catalog.UpsertInput
	if err := decodeJSON(r, &input); err != nil {
		writeError(w, err)
		return
	}
	wt, err := s.catalog.Create(r.Context(), user.ID, input)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, wt)
}

func (s *Server) handleUpdateWorkType(w http.ResponseWriter, r *http.Request, user *auth.User) {
	id, err := parsePathID(r, "id")
	if err != nil {
		writeError(w, err)
		return
	}
	var input catalog.UpsertInput
	if err := decodeJSON(r, &input); err != nil {
		writeError(w, err)
		return
	}
	wt, err := s.catalog.Update(r.Context(), user.ID, id, input)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, wt)
}

func (s *Server) handleToggleWorkType(w http.ResponseWriter, r *http.Request, user *auth.User) {
	id, err := parsePathID(r, "id")
	if err != nil {
		writeError(w, err)
		return
	}
	var body struct {
		IsActive bool `json:"is_active"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeError(w, err)
		return
	}
	wt, err := s.catalog.SetActive(r.Context(), user.ID, id, body.IsActive)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, wt)
}

func (s *Server) handleListOrders(w http.ResponseWriter, r *http.Request, user *auth.User) {
	pid := parseQueryInt64Opt(r, "profile_id")
	list, err := s.orders.List(r.Context(), user.ID, orders.ListFilter{
		ProfileID:   pid,
		Status:      r.URL.Query().Get("status"),
		ClientName:  r.URL.Query().Get("client"),
		Search:      r.URL.Query().Get("search"),
		OverdueOnly: r.URL.Query().Get("overdue") == "true",
		SortBy:      r.URL.Query().Get("sort"),
	})
	if err != nil {
		writeError(w, err)
		return
	}
	if list == nil {
		list = []orders.Order{}
	}
	writeJSON(w, http.StatusOK, list)
}

func (s *Server) handleCreateOrder(w http.ResponseWriter, r *http.Request, user *auth.User) {
	var input orders.CreateInput
	if err := decodeJSON(r, &input); err != nil {
		writeError(w, err)
		return
	}
	detail, err := s.orders.Create(r.Context(), user.ID, input)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, detail)
}

func (s *Server) handleGetOrder(w http.ResponseWriter, r *http.Request, user *auth.User) {
	id, err := parsePathID(r, "id")
	if err != nil {
		writeError(w, err)
		return
	}
	detail, err := s.orders.GetDetail(r.Context(), user.ID, id)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, detail)
}

func (s *Server) handleUpdateOrder(w http.ResponseWriter, r *http.Request, user *auth.User) {
	id, err := parsePathID(r, "id")
	if err != nil {
		writeError(w, err)
		return
	}
	var input orders.UpdateInput
	if err := decodeJSON(r, &input); err != nil {
		writeError(w, err)
		return
	}
	detail, err := s.orders.Update(r.Context(), user.ID, id, input)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, detail)
}

func (s *Server) handleUpdateOrderStatus(w http.ResponseWriter, r *http.Request, user *auth.User) {
	id, err := parsePathID(r, "id")
	if err != nil {
		writeError(w, err)
		return
	}
	var body struct {
		Status  string `json:"status"`
		Comment string `json:"comment"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeError(w, err)
		return
	}
	detail, err := s.orders.UpdateStatus(r.Context(), user.ID, id, body.Status, body.Comment)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, detail)
}

func (s *Server) handleSetOrderPaid(w http.ResponseWriter, r *http.Request, user *auth.User) {
	id, err := parsePathID(r, "id")
	if err != nil {
		writeError(w, err)
		return
	}
	var body struct {
		IsPaid bool `json:"is_paid"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeError(w, err)
		return
	}
	detail, err := s.orders.SetPaid(r.Context(), user.ID, id, body.IsPaid)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, detail)
}

func (s *Server) handleDeleteOrder(w http.ResponseWriter, r *http.Request, user *auth.User) {
	id, err := parsePathID(r, "id")
	if err != nil {
		writeError(w, err)
		return
	}
	if err := s.orders.Delete(r.Context(), user.ID, id); err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleListClients(w http.ResponseWriter, r *http.Request, user *auth.User) {
	pid, err := parseQueryInt64Required(r, "profile_id")
	if err != nil {
		writeError(w, err)
		return
	}
	list, err := s.orders.ListClients(r.Context(), user.ID, pid)
	if err != nil {
		writeError(w, err)
		return
	}
	if list == nil {
		list = []orders.Client{}
	}
	writeJSON(w, http.StatusOK, list)
}

func (s *Server) handleListWorkEntries(w http.ResponseWriter, r *http.Request, user *auth.User) {
	q := r.URL.Query()
	resp, err := s.timesheet.List(r.Context(), user.ID, timesheet.ListFilter{
		Month:        q.Get("month"),
		Date:         q.Get("date"),
		ProfileID:    parseQueryInt64Opt(r, "profile_id"),
		WorkTypeID:   parseQueryInt64Opt(r, "work_type_id"),
		OrderID:      parseQueryInt64Opt(r, "order_id"),
		UnlinkedOnly: q.Get("unlinked") == "true",
	})
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, resp)
}

func (s *Server) handleCreateWorkEntry(w http.ResponseWriter, r *http.Request, user *auth.User) {
	var input timesheet.CreateInput
	if err := decodeJSON(r, &input); err != nil {
		writeError(w, err)
		return
	}
	entry, err := s.timesheet.Create(r.Context(), user.ID, input)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, entry)
}

func (s *Server) handleUpdateWorkEntry(w http.ResponseWriter, r *http.Request, user *auth.User) {
	id, err := parsePathID(r, "id")
	if err != nil {
		writeError(w, err)
		return
	}
	var input timesheet.UpdateInput
	if err := decodeJSON(r, &input); err != nil {
		writeError(w, err)
		return
	}
	entry, err := s.timesheet.Update(r.Context(), user.ID, id, input)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, entry)
}

func (s *Server) handleSetWorkEntryPaid(w http.ResponseWriter, r *http.Request, user *auth.User) {
	id, err := parsePathID(r, "id")
	if err != nil {
		writeError(w, err)
		return
	}
	var body struct {
		IsPaid bool `json:"is_paid"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeError(w, err)
		return
	}
	entry, err := s.timesheet.SetPaid(r.Context(), user.ID, id, body.IsPaid)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, entry)
}

func (s *Server) handleDeleteWorkEntry(w http.ResponseWriter, r *http.Request, user *auth.User) {
	id, err := parsePathID(r, "id")
	if err != nil {
		writeError(w, err)
		return
	}
	if err := s.timesheet.Delete(r.Context(), user.ID, id); err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleGetAccrualsOverview(w http.ResponseWriter, r *http.Request, user *auth.User) {
	q := r.URL.Query()
	ov, err := s.accruals.GetOverview(r.Context(), user.ID, q.Get("month"), parseQueryInt64Opt(r, "profile_id"))
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, ov)
}

func (s *Server) handleCreateAccrual(w http.ResponseWriter, r *http.Request, user *auth.User) {
	var input accruals.AccrualInput
	if err := decodeJSON(r, &input); err != nil {
		writeError(w, err)
		return
	}
	item, err := s.accruals.CreateAccrual(r.Context(), user.ID, input)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, item)
}

func (s *Server) handleSetAccrualPaid(w http.ResponseWriter, r *http.Request, user *auth.User) {
	id, err := parsePathID(r, "id")
	if err != nil {
		writeError(w, err)
		return
	}
	var body struct {
		IsPaid bool `json:"is_paid"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeError(w, err)
		return
	}
	item, err := s.accruals.SetAccrualPaid(r.Context(), user.ID, id, body.IsPaid)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, item)
}

func (s *Server) handleCloseMonth(w http.ResponseWriter, r *http.Request, user *auth.User) {
	var body struct {
		ProfileID int64  `json:"profile_id"`
		YearMonth string `json:"year_month"`
		Note      string `json:"note"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeError(w, err)
		return
	}
	if err := s.accruals.CloseMonth(r.Context(), user.ID, body.ProfileID, body.YearMonth, body.Note); err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleReopenMonth(w http.ResponseWriter, r *http.Request, user *auth.User) {
	pid, err := parseQueryInt64Required(r, "profile_id")
	if err != nil {
		writeError(w, err)
		return
	}
	ym := r.URL.Query().Get("month")
	if err := s.accruals.ReopenMonth(r.Context(), user.ID, pid, ym); err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleDeleteAccrual(w http.ResponseWriter, r *http.Request, user *auth.User) {
	id, err := parsePathID(r, "id")
	if err != nil {
		writeError(w, err)
		return
	}
	if err := s.accruals.DeleteAccrual(r.Context(), user.ID, id); err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleUpsertSalarySetting(w http.ResponseWriter, r *http.Request, user *auth.User) {
	var input accruals.SalarySettingInput
	if err := decodeJSON(r, &input); err != nil {
		writeError(w, err)
		return
	}
	if err := s.accruals.UpsertSalarySetting(r.Context(), user.ID, input); err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleUpsertSalaryOverride(w http.ResponseWriter, r *http.Request, user *auth.User) {
	var input accruals.SalaryOverrideInput
	if err := decodeJSON(r, &input); err != nil {
		writeError(w, err)
		return
	}
	if err := s.accruals.UpsertMonthlyOverride(r.Context(), user.ID, input); err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleDeleteSalaryOverride(w http.ResponseWriter, r *http.Request, user *auth.User) {
	pid, err := parseQueryInt64Required(r, "profile_id")
	if err != nil {
		writeError(w, err)
		return
	}
	ym := r.URL.Query().Get("month")
	if err := s.accruals.ClearMonthlyOverride(r.Context(), user.ID, pid, ym); err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleGetAttendanceCalendar(w http.ResponseWriter, r *http.Request, user *auth.User) {
	pid, err := parseQueryInt64Required(r, "profile_id")
	if err != nil {
		writeError(w, err)
		return
	}
	cal, err := s.accruals.GetMonthCalendar(r.Context(), user.ID, pid, r.URL.Query().Get("month"))
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, cal)
}

func (s *Server) handleSetDayStatus(w http.ResponseWriter, r *http.Request, user *auth.User) {
	var input accruals.DayStatusInput
	if err := decodeJSON(r, &input); err != nil {
		writeError(w, err)
		return
	}
	if err := s.accruals.SetDayStatuses(r.Context(), user.ID, input); err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleAddDayEvent(w http.ResponseWriter, r *http.Request, user *auth.User) {
	var input accruals.DayEventInput
	if err := decodeJSON(r, &input); err != nil {
		writeError(w, err)
		return
	}
	ev, err := s.accruals.AddDayEvent(r.Context(), user.ID, input)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, ev)
}

func (s *Server) handleDeleteDayEvent(w http.ResponseWriter, r *http.Request, user *auth.User) {
	id, err := parsePathID(r, "id")
	if err != nil {
		writeError(w, err)
		return
	}
	if err := s.accruals.DeleteDayEvent(r.Context(), user.ID, id); err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleConfirmPayout(w http.ResponseWriter, r *http.Request, user *auth.User) {
	var input accruals.ConfirmPayoutInput
	if err := decodeJSON(r, &input); err != nil {
		writeError(w, err)
		return
	}
	payout, err := s.accruals.ConfirmPayout(r.Context(), user.ID, input)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, payout)
}

func (s *Server) handleResetPayout(w http.ResponseWriter, r *http.Request, user *auth.User) {
	var input struct {
		ProfileID int64  `json:"profile_id"`
		YearMonth string `json:"year_month"`
		Kind      string `json:"kind"`
	}
	if err := decodeJSON(r, &input); err != nil {
		writeError(w, err)
		return
	}
	if err := s.accruals.ResetPayout(r.Context(), user.ID, input.ProfileID, input.YearMonth, input.Kind); err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleDashboard(w http.ResponseWriter, r *http.Request, user *auth.User) {
	q := r.URL.Query()
	resp, err := s.analytics.GetDashboard(
		r.Context(),
		user.ID,
		q.Get("month"),
		q.Get("compare_month"),
		q.Get("date"),
		parseQueryInt64Opt(r, "profile_id"),
	)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, resp)
}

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
	data, filename, err := s.settings.ExportCSV(r.Context(), user.ID, q.Get("month"), parseQueryInt64Opt(r, "profile_id"))
	if err != nil {
		writeError(w, err)
		return
	}
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="`+filename+`"`)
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

func (s *Server) spaHandler(rootFS fs.FS) http.Handler {
	fileServer := http.FileServer(http.FS(rootFS))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/api/") {
			writeJSON(w, http.StatusNotFound, map[string]any{"error": map[string]string{"code": "not_found", "message": "маршрут не найден"}})
			return
		}
		clean := strings.TrimPrefix(filepath.ToSlash(filepath.Clean(r.URL.Path)), "/")
		if clean == "" || clean == "." {
			clean = "index.html"
		}
		if f, err := rootFS.Open(clean); err == nil {
			_ = f.Close()
			fileServer.ServeHTTP(w, r)
			return
		}
		// Fallback to index.html for SPA client routing.
		r2 := r.Clone(r.Context())
		r2.URL.Path = "/"
		fileServer.ServeHTTP(w, r2)
	})
}

func setSessionCookie(w http.ResponseWriter, r *http.Request, token string, expiresAt time.Time) {
	isHTTPS := r.TLS != nil || strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https")
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookieName,
		Value:    token,
		Path:     "/",
		Expires:  expiresAt,
		HttpOnly: true,
		Secure:   isHTTPS,
		SameSite: http.SameSiteLaxMode,
	})
}

func decodeJSON(r *http.Request, dst any) error {
	defer r.Body.Close()
	dec := json.NewDecoder(io.LimitReader(r.Body, 2<<20))
	if err := dec.Decode(dst); err != nil {
		return model.NewValidationError("некорректный формат JSON")
	}
	return nil
}

func parsePathID(r *http.Request, name string) (int64, error) {
	raw := r.PathValue(name)
	id, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || id <= 0 {
		return 0, model.NewValidationError("некорректный идентификатор")
	}
	return id, nil
}

func parseQueryInt64Opt(r *http.Request, key string) *int64 {
	raw := strings.TrimSpace(r.URL.Query().Get(key))
	if raw == "" || raw == "all" {
		return nil
	}
	v, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || v <= 0 {
		return nil
	}
	return &v
}

func parseQueryInt64Required(r *http.Request, key string) (int64, error) {
	raw := strings.TrimSpace(r.URL.Query().Get(key))
	v, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || v <= 0 {
		return 0, model.NewValidationError("некорректный параметр " + key)
	}
	return v, nil
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func writeError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, model.ErrValidation):
		writeJSON(w, http.StatusBadRequest, map[string]any{
			"error": map[string]string{"code": "validation_error", "message": err.Error()},
		})
	case errors.Is(err, model.ErrUnauthorized):
		writeJSON(w, http.StatusUnauthorized, map[string]any{
			"error": map[string]string{"code": "unauthorized", "message": "требуется авторизация"},
		})
	case errors.Is(err, model.ErrForbidden):
		writeJSON(w, http.StatusForbidden, map[string]any{
			"error": map[string]string{"code": "forbidden", "message": "доступ запрещён"},
		})
	case errors.Is(err, model.ErrNotFound):
		writeJSON(w, http.StatusNotFound, map[string]any{
			"error": map[string]string{"code": "not_found", "message": "запись не найдена"},
		})
	case errors.Is(err, model.ErrConflict):
		msg := "учётная запись уже инициализирована"
		var ce model.ConflictError
		if errors.As(err, &ce) && ce.Message != "" {
			msg = ce.Message
		}
		writeJSON(w, http.StatusConflict, map[string]any{
			"error": map[string]string{"code": "conflict", "message": msg},
		})
	default:
		log.Printf("internal server error: %v", err)
		writeJSON(w, http.StatusInternalServerError, map[string]any{
			"error": map[string]string{"code": "internal_error", "message": "внутренняя ошибка сервера"},
		})
	}
}

func withSecurityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "SAMEORIGIN")
		w.Header().Set("Referrer-Policy", "strict-origin-when-cross-origin")
		next.ServeHTTP(w, r)
	})
}

type loginRateLimiter struct {
	mu       sync.Mutex
	maxFails int
	window   time.Duration
	fails    map[string][]time.Time
}

func newLoginRateLimiter(maxFails int, window time.Duration) *loginRateLimiter {
	return &loginRateLimiter{
		maxFails: maxFails,
		window:   window,
		fails:    make(map[string][]time.Time),
	}
}

func (l *loginRateLimiter) Allow(key string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := time.Now()
	cutoff := now.Add(-l.window)
	recent := l.prune(key, cutoff)
	return len(recent) < l.maxFails
}

func (l *loginRateLimiter) RecordFailure(key string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := time.Now()
	cutoff := now.Add(-l.window)
	recent := l.prune(key, cutoff)
	l.fails[key] = append(recent, now)
}

func (l *loginRateLimiter) Reset(key string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.fails, key)
}

func (l *loginRateLimiter) prune(key string, cutoff time.Time) []time.Time {
	entries := l.fails[key]
	if len(entries) == 0 {
		return nil
	}
	idx := 0
	for _, ts := range entries {
		if ts.After(cutoff) {
			entries[idx] = ts
			idx++
		}
	}
	if idx == 0 {
		delete(l.fails, key)
		return nil
	}
	entries = entries[:idx]
	l.fails[key] = entries
	return entries
}

func clientIP(r *http.Request) string {
	host := r.RemoteAddr
	if h, _, err := net.SplitHostPort(r.RemoteAddr); err == nil {
		host = h
	}
	if host == "127.0.0.1" || host == "::1" || host == "" {
		if xri := strings.TrimSpace(r.Header.Get("X-Real-IP")); xri != "" {
			return xri
		}
	}
	return host
}
