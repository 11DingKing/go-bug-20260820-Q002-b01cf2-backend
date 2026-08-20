package http

import (
	"errors"
	"net/http"

	"github.com/go-chi/chi/v5"

	"skillflow/internal/domain"
)

func handleListFailures(deps *Dependencies) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		page, pageSize := parsePage(r)
		status := domain.FailureStatus(r.URL.Query().Get("status"))
		failures, total, err := deps.FailureSvc.List(r.Context(), status, page, pageSize)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "list_error", err.Error())
			return
		}
		resp := make([]FailureResponse, 0, len(failures))
		for _, f := range failures {
			resp = append(resp, failureToResponse(&f))
		}
		writeJSON(w, http.StatusOK, paginate(resp, page, pageSize, total))
	}
}

func handleGetFailure(deps *Dependencies) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id := chi.URLParam(r, "id")
		if id == "" {
			writeError(w, http.StatusBadRequest, "bad_request", "id is required")
			return
		}
		failure, err := deps.FailureSvc.Get(r.Context(), id)
		if err != nil {
			writeError(w, http.StatusNotFound, "not_found", "permanent failure not found")
			return
		}
		writeJSON(w, http.StatusOK, failureToResponse(failure))
	}
}

func handleRetryFailure(deps *Dependencies) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id := chi.URLParam(r, "id")
		if id == "" {
			writeError(w, http.StatusBadRequest, "bad_request", "id is required")
			return
		}
		failure, err := deps.FailureSvc.MarkManualRetry(r.Context(), id)
		if err != nil {
			if errors.Is(err, domain.ErrPermanentFailure) {
				writeError(w, http.StatusConflict, "already_retried", err.Error())
				return
			}
			writeError(w, http.StatusInternalServerError, "retry_error", err.Error())
			return
		}
		if deps.AuditSvc != nil {
			_ = deps.AuditSvc.Record(r.Context(), "system",
				domain.AuditActionManualRetry, "failure", id,
				"entity="+failure.EntityType+":"+failure.EntityID)
		}
		writeJSON(w, http.StatusOK, failureToResponse(failure))
	}
}
