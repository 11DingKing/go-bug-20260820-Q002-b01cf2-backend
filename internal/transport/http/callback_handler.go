package http

import (
	"errors"
	"net/http"

	"github.com/go-chi/chi/v5"

	"skillflow/internal/domain"
)

func handleListCallbacks(deps *Dependencies) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		page, pageSize := parsePage(r)
		status := domain.CallbackStatus(r.URL.Query().Get("status"))
		receipts, total, err := deps.CallbackSvc.List(r.Context(), status, page, pageSize)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "list_error", err.Error())
			return
		}
		resp := make([]CallbackResponse, 0, len(receipts))
		for _, c := range receipts {
			resp = append(resp, callbackToResponse(&c))
		}
		writeJSON(w, http.StatusOK, paginate(resp, page, pageSize, total))
	}
}

func handleGetCallback(deps *Dependencies) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id := chi.URLParam(r, "id")
		if id == "" {
			writeError(w, http.StatusBadRequest, "bad_request", "id is required")
			return
		}
		receipt, err := deps.CallbackSvc.Get(r.Context(), id)
		if err != nil {
			writeError(w, http.StatusNotFound, "not_found", "callback receipt not found")
			return
		}
		writeJSON(w, http.StatusOK, callbackToResponse(receipt))
	}
}

func handleRetryCallback(deps *Dependencies) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id := chi.URLParam(r, "id")
		if id == "" {
			writeError(w, http.StatusBadRequest, "bad_request", "id is required")
			return
		}
		receipt, err := deps.CallbackSvc.Retry(r.Context(), id)
		if err != nil {
			if errors.Is(err, domain.ErrInvalidTransition) {
				writeError(w, http.StatusConflict, "invalid_transition", err.Error())
				return
			}
			writeError(w, http.StatusInternalServerError, "retry_error", err.Error())
			return
		}
		if deps.AuditSvc != nil {
			_ = deps.AuditSvc.Record(r.Context(), "system",
				domain.AuditActionManualRetry, "callback", id,
				"attempts="+itoa(receipt.Attempts))
		}
		writeJSON(w, http.StatusOK, callbackToResponse(receipt))
	}
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var buf [20]byte
	pos := len(buf)
	neg := n < 0
	if neg {
		n = -n
	}
	for n > 0 {
		pos--
		buf[pos] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		pos--
		buf[pos] = '-'
	}
	return string(buf[pos:])
}
