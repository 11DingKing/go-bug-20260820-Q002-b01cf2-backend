package http

import (
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"

	"skillflow/internal/domain"
)

func handleListAudit(deps *Dependencies) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		page, pageSize := parsePage(r)
		q := r.URL.Query()
		query := domain.AuditQuery{
			Actor:      q.Get("actor"),
			Action:     domain.AuditAction(q.Get("action")),
			EntityType: q.Get("entity_type"),
			EntityID:   q.Get("entity_id"),
			PageSize:   pageSize,
			Cursor:     (page - 1) * pageSize,
		}
		if v := q.Get("start_time"); v != "" {
			if t, err := time.Parse(time.RFC3339, v); err == nil {
				query.StartTime = &t
			}
		}
		if v := q.Get("end_time"); v != "" {
			if t, err := time.Parse(time.RFC3339, v); err == nil {
				query.EndTime = &t
			}
		}
		records, total, err := deps.AuditSvc.Query(r.Context(), query)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "list_error", err.Error())
			return
		}
		resp := make([]AuditResponse, 0, len(records))
		for _, rec := range records {
			resp = append(resp, auditToResponse(&rec))
		}
		writeJSON(w, http.StatusOK, paginate(resp, page, pageSize, total))
	}
}

var _ = chi.URLParam
