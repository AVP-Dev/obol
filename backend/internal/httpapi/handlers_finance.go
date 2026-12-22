package httpapi

import (
	"net/http"

	"github.com/avpdev/obol/internal/accruals"
	"github.com/avpdev/obol/internal/auth"
)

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
		q.Get("from_month"),
		q.Get("to_month"),
		parseQueryInt64Opt(r, "profile_id"),
	)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, resp)
}
