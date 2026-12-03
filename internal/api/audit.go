package api

import (
	"net/http"
	"strconv"

	"huistaak/internal/model"
)

// listAudit returns the audit log, newest first.
// Query params: limit (default 100, max 500), offset, entity_type
// (member|task|instance|shopping), member_id.
func (s *Server) listAudit(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()

	limit := 100
	if v, err := strconv.Atoi(q.Get("limit")); err == nil && v >= 1 && v <= 500 {
		limit = v
	}
	offset := 0
	if v, err := strconv.Atoi(q.Get("offset")); err == nil && v >= 0 {
		offset = v
	}

	entityType := q.Get("entity_type")
	switch entityType {
	case "", "member", "task", "instance", "shopping":
	default:
		apiError(w, http.StatusBadRequest, "invalid entity_type")
		return
	}

	var memberID *int64
	if mid := q.Get("member_id"); mid != "" {
		v, err := strconv.ParseInt(mid, 10, 64)
		if err != nil || v < 1 {
			apiError(w, http.StatusBadRequest, "invalid member_id")
			return
		}
		memberID = &v
	}

	entries, err := s.Store.ListAudit(r.Context(), limit, offset, entityType, memberID)
	if err != nil {
		handleStoreError(w, err)
		return
	}
	if entries == nil {
		entries = []model.AuditEntry{}
	}
	writeJSON(w, http.StatusOK, entries)
}

