package http

import (
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"

	"skillflow/internal/domain"
	"skillflow/internal/service"
)

func handleSubmitTraining(deps *Dependencies) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req SubmitTrainingRequest
		if err := decodeJSON(r, &req); err != nil {
			writeError(w, http.StatusBadRequest, "bad_request", "invalid JSON: "+err.Error())
			return
		}
		priority := domain.Priority(req.Priority)
		if !priority.Valid() {
			writeError(w, http.StatusBadRequest, "invalid_priority", "invalid priority value")
			return
		}
		eventTime, err := time.Parse(time.RFC3339, req.EventTime)
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid_event_time", "event_time must be RFC3339")
			return
		}
		docs := make([]service.IngestStep, 0, len(req.Steps))
		for _, d := range req.Steps {
			docs = append(docs, service.IngestStep{
				Type:    domain.StepType(d.Type),
				Format:  domain.StepFormat(d.Format),
				Content: d.Content,
			})
		}
		ingestReq := service.IngestRequest{
			ReporterID:       req.ReporterID,
			OrganizerCode:    req.OrganizerCode,
			ReceiverCode:     req.ReceiverCode,
			Priority:         priority,
			Steps:            docs,
			IsRerecovery:     req.IsRerecovery,
			OriginalCohortID: req.OriginalCohortID,
		}
		arrivalSeq := int(time.Now().UnixNano())
		result, err := deps.IngestSvc.Ingest(r.Context(), ingestReq, req.TrainingSeq, arrivalSeq, eventTime)
		if err != nil {
			if errors.Is(err, domain.ErrCohortAlreadyExists) {
				writeError(w, http.StatusConflict, "cohort_exists", err.Error())
				return
			}
			if errors.Is(err, domain.ErrValidationFailed) {
				writeError(w, http.StatusBadRequest, "validation_error", err.Error())
				return
			}
			writeError(w, http.StatusInternalServerError, "internal_error", err.Error())
			return
		}
		if deps.CapacitySvc != nil {
			qResult, qErr := deps.CapacitySvc.CheckAndAdmit(r.Context(), result.CohortID, priority)
			if qErr != nil {
				writeError(w, http.StatusInternalServerError, "capacity_error", qErr.Error())
				return
			}
			if qResult.Decision == domain.CapacityDecisionRejected {
				writeError(w, http.StatusServiceUnavailable, "capacity_rejected", qResult.Reason)
				return
			}
		}
		if deps.AuditSvc != nil {
			_ = deps.AuditSvc.Record(r.Context(), req.ReporterID,
				domain.AuditActionCohortSubmitted, "cohort", result.CohortID,
				"organizer="+req.OrganizerCode)
		}
		writeJSON(w, http.StatusCreated, SubmitTrainingResponse{
			CohortID:  result.CohortID,
			StepIDs:   result.StepIDs,
			Status:    string(result.Status),
			ShardRefs: result.ShardRefs,
		})
	}
}

func handleListCohorts(deps *Dependencies) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		page, pageSize := parsePage(r)
		status := domain.CohortStatus(r.URL.Query().Get("status"))
		cohorts, total, err := deps.CohortRepo.List(r.Context(), status, page, pageSize)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "list_error", err.Error())
			return
		}
		resp := make([]CohortResponse, 0, len(cohorts))
		for _, b := range cohorts {
			resp = append(resp, cohortToResponse(&b))
		}
		writeJSON(w, http.StatusOK, paginate(resp, page, pageSize, total))
	}
}

func handleGetCohort(deps *Dependencies) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id := chi.URLParam(r, "id")
		if id == "" {
			writeError(w, http.StatusBadRequest, "bad_request", "id is required")
			return
		}
		cohort, err := deps.CohortRepo.GetByID(r.Context(), id)
		if err != nil {
			if errors.Is(err, domain.ErrCohortNotFound) {
				writeError(w, http.StatusNotFound, "not_found", "cohort not found")
				return
			}
			writeError(w, http.StatusInternalServerError, "internal_error", err.Error())
			return
		}
		writeJSON(w, http.StatusOK, cohortToResponse(cohort))
	}
}

var _ = json.Marshal
