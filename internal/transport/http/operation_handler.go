package http

import (
	"errors"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"

	"skillflow/internal/domain"
)

func handleListOperations(deps *Dependencies) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		page, pageSize := parsePage(r)
		status := domain.OperationStatus(r.URL.Query().Get("status"))
		operations, total, err := deps.ScheduleSvc.ListOperations(r.Context(), status, page, pageSize)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "list_error", err.Error())
			return
		}
		resp := make([]OperationResponse, 0, len(operations))
		for _, t := range operations {
			resp = append(resp, operationToResponse(&t))
		}
		writeJSON(w, http.StatusOK, paginate(resp, page, pageSize, total))
	}
}

func handleGetOperation(deps *Dependencies) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id := chi.URLParam(r, "id")
		if id == "" {
			writeError(w, http.StatusBadRequest, "bad_request", "id is required")
			return
		}
		operation, err := deps.ScheduleSvc.GetOperation(r.Context(), id)
		if err != nil {
			if errors.Is(err, domain.ErrOperationNotFound) {
				writeError(w, http.StatusNotFound, "not_found", "operation not found")
				return
			}
			writeError(w, http.StatusInternalServerError, "internal_error", err.Error())
			return
		}
		writeJSON(w, http.StatusOK, operationToResponse(operation))
	}
}

func handleClaimOperation(deps *Dependencies) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req ClaimOperationRequest
		if err := decodeJSON(r, &req); err != nil {
			writeError(w, http.StatusBadRequest, "bad_request", "invalid JSON: "+err.Error())
			return
		}
		if req.Assignee == "" {
			writeError(w, http.StatusBadRequest, "bad_request", "assignee is required")
			return
		}
		operation, err := deps.ScheduleSvc.AssignOperation(r.Context(), req.Assignee)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "claim_error", err.Error())
			return
		}
		if operation == nil {
			writeJSON(w, http.StatusOK, map[string]any{
				"operation": nil,
				"message":   "no pending operations available",
			})
			return
		}
		if deps.AuditSvc != nil {
			_ = deps.AuditSvc.Record(r.Context(), req.Assignee,
				domain.AuditActionOperationClaimed, "operation", operation.ID,
				"cohort="+operation.CohortID)
		}
		writeJSON(w, http.StatusOK, operationToResponse(operation))
	}
}

func handleCompleteOperation(deps *Dependencies) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id := chi.URLParam(r, "id")
		if id == "" {
			writeError(w, http.StatusBadRequest, "bad_request", "id is required")
			return
		}
		var req CompleteOperationRequest
		_ = decodeJSON(r, &req)
		result := req.Result
		if result == "" {
			result = "manual_complete"
		}
		operation, err := deps.ScheduleSvc.CompleteOperation(r.Context(), id, result)
		if err != nil {
			if errors.Is(err, domain.ErrLeaseExpired) {
				writeError(w, http.StatusConflict, "lease_expired", err.Error())
				return
			}
			if errors.Is(err, domain.ErrInvalidTransition) {
				writeError(w, http.StatusConflict, "invalid_transition", err.Error())
				return
			}
			writeError(w, http.StatusInternalServerError, "internal_error", err.Error())
			return
		}
		if deps.AuditSvc != nil {
			_ = deps.AuditSvc.Record(r.Context(), operation.Assignee,
				domain.AuditActionOperationCompleted, "operation", operation.ID,
				"result="+result)
		}
		writeJSON(w, http.StatusOK, operationToResponse(operation))
	}
}

var _ = time.Now
