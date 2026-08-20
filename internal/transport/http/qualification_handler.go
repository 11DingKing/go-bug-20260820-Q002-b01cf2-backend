package http

import (
	"errors"
	"net/http"

	"github.com/go-chi/chi/v5"

	"skillflow/internal/domain"
)

func handleListQualification(deps *Dependencies) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		page, pageSize := parsePage(r)
		entries, total, err := deps.QualificationSvc.List(r.Context(), page, pageSize)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "list_error", err.Error())
			return
		}
		resp := make([]QualificationEntryResponse, 0, len(entries))
		for _, e := range entries {
			resp = append(resp, qualificationToResponse(&e))
		}
		writeJSON(w, http.StatusOK, paginate(resp, page, pageSize, total))
	}
}

func handleGetQualification(deps *Dependencies) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id := chi.URLParam(r, "id")
		if id == "" {
			writeError(w, http.StatusBadRequest, "bad_request", "id is required")
			return
		}
		entry, err := deps.QualificationSvc.Get(r.Context(), id)
		if err != nil {
			if errors.Is(err, domain.ErrQualificationEntryExists) {
				writeError(w, http.StatusNotFound, "not_found", "qualification entry not found")
				return
			}
			writeError(w, http.StatusInternalServerError, "internal_error", err.Error())
			return
		}
		writeJSON(w, http.StatusOK, qualificationToResponse(entry))
	}
}
