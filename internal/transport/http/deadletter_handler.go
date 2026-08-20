package http

import (
	"errors"
	"net/http"

	"github.com/go-chi/chi/v5"

	"skillflow/internal/domain"
)

func handleListDeadLetters(deps *Dependencies) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		page, pageSize := parsePage(r)
		status := domain.FailureStatus(r.URL.Query().Get("status"))
		items, total, err := deps.DeadLetterSvc.List(r.Context(), status, page, pageSize)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "list_error", err.Error())
			return
		}
		resp := make([]FailureResponse, 0, len(items))
		for i := range items {
			resp = append(resp, failureToResponse(&items[i]))
		}
		writeJSON(w, http.StatusOK, paginate(resp, page, pageSize, total))
	}
}

func handleGetDeadLetter(deps *Dependencies) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id := chi.URLParam(r, "id")
		if id == "" {
			writeError(w, http.StatusBadRequest, "bad_request", "id is required")
			return
		}
		failure, err := deps.DeadLetterSvc.Get(r.Context(), id)
		if err != nil {
			writeError(w, http.StatusNotFound, "not_found", "dead letter not found")
			return
		}
		writeJSON(w, http.StatusOK, failureToResponse(failure))
	}
}

func handleRequeueDeadLetter(deps *Dependencies) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id := chi.URLParam(r, "id")
		if id == "" {
			writeError(w, http.StatusBadRequest, "bad_request", "id is required")
			return
		}
		failure, err := deps.DeadLetterSvc.Requeue(r.Context(), id)
		if err != nil {
			if errors.Is(err, domain.ErrPermanentFailure) {
				writeError(w, http.StatusConflict, "already_retried", err.Error())
				return
			}
			writeError(w, http.StatusInternalServerError, "requeue_error", err.Error())
			return
		}
		if deps.AuditSvc != nil {
			_ = deps.AuditSvc.Record(r.Context(), "system",
				domain.AuditActionManualRetry, "dead_letter", id,
				"entity="+failure.EntityType+":"+failure.EntityID)
		}
		writeJSON(w, http.StatusOK, failureToResponse(failure))
	}
}
