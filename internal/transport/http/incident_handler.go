package http

import (
	"errors"
	"net/http"

	"github.com/go-chi/chi/v5"

	"skillflow/internal/domain"
)

func handleListIncident(deps *Dependencies) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		page, pageSize := parsePage(r)
		status := domain.IncidentStatus(r.URL.Query().Get("status"))
		parts, total, err := deps.IncidentSvc.List(r.Context(), status, page, pageSize)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "list_error", err.Error())
			return
		}
		resp := make([]IncidentResponse, 0, len(parts))
		for _, q := range parts {
			resp = append(resp, incidentToResponse(&q))
		}
		writeJSON(w, http.StatusOK, paginate(resp, page, pageSize, total))
	}
}

func handleGetIncident(deps *Dependencies) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id := chi.URLParam(r, "id")
		if id == "" {
			writeError(w, http.StatusBadRequest, "bad_request", "id is required")
			return
		}
		part, err := deps.IncidentSvc.Get(r.Context(), id)
		if err != nil {
			writeError(w, http.StatusNotFound, "not_found", "isolated part not found")
			return
		}
		writeJSON(w, http.StatusOK, incidentToResponse(part))
	}
}

func handleRerecovery(deps *Dependencies) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id := chi.URLParam(r, "id")
		if id == "" {
			writeError(w, http.StatusBadRequest, "bad_request", "id is required")
			return
		}
		part, err := deps.IncidentSvc.Get(r.Context(), id)
		if err != nil {
			writeError(w, http.StatusNotFound, "not_found", "isolated part not found")
			return
		}
		_, err = deps.IncidentSvc.Notify(r.Context(), id)
		if err != nil {
			if errors.Is(err, domain.ErrInvalidTransition) {
				writeError(w, http.StatusConflict, "invalid_transition", err.Error())
				return
			}
			writeError(w, http.StatusInternalServerError, "notify_error", err.Error())
			return
		}
		_, err = deps.IncidentSvc.AllowRerecovery(r.Context(), id)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "rerecovery_error", err.Error())
			return
		}
		if deps.AuditSvc != nil {
			_ = deps.AuditSvc.Record(r.Context(), "system",
				domain.AuditActionRerecovery, "incident", id,
				"cohort="+part.CohortID)
		}
		updated, _ := deps.IncidentSvc.Get(r.Context(), id)
		if updated != nil {
			writeJSON(w, http.StatusOK, incidentToResponse(updated))
		} else {
			writeJSON(w, http.StatusOK, incidentToResponse(part))
		}
	}
}
