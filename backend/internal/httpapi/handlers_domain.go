package httpapi

import (
	"net/http"

	"github.com/avpdev/obol/internal/auth"
	"github.com/avpdev/obol/internal/catalog"
	"github.com/avpdev/obol/internal/orders"
	"github.com/avpdev/obol/internal/profiles"
	"github.com/avpdev/obol/internal/timesheet"
)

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
