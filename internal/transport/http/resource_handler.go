package http

import (
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"
	"skillflow/internal/resource"
)

func mountResourceRoutes(r chi.Router, deps *Dependencies) {
	r.Post("/resources", handleCreateResource(deps))
	r.Patch("/resources/{id}/state", handleResourceState(deps))
	r.Get("/resource-windows", handleListResourceWindows(deps))
	r.Post("/resource-windows", handleCreateResourceWindow(deps))
	r.Post("/resource-windows/{id}/lock", handleLockResourceWindow(deps))
	r.Post("/reservations/{id}/cancel", handleCancelReservation(deps))
	r.Post("/compensations", handleCreateCompensation(deps))
	r.Post("/assessments", handleSubmitAssessment(deps))
	r.Post("/releases", handleIssueRelease(deps))
}

func requestActor(r *http.Request) resource.Actor {
	return resource.Actor{ID: r.Header.Get("X-Actor-ID"), Role: resource.Role(r.Header.Get("X-Actor-Role")), Organization: r.Header.Get("X-Actor-Organization")}
}

func resourceError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, resource.ErrForbidden):
		writeError(w, http.StatusForbidden, "forbidden", err.Error())
	case errors.Is(err, resource.ErrNotFound):
		writeError(w, http.StatusNotFound, "not_found", err.Error())
	case errors.Is(err, resource.ErrConflict), errors.Is(err, resource.ErrInvalidTransition):
		writeError(w, http.StatusConflict, "conflict", err.Error())
	case errors.Is(err, resource.ErrUnsafeRelease):
		writeError(w, http.StatusUnprocessableEntity, "unsafe_release", err.Error())
	default:
		writeError(w, http.StatusBadRequest, "invalid_request", err.Error())
	}
}

func handleCreateResource(deps *Dependencies) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req resource.ResourceUnit
		if err := decodeJSON(r, &req); err != nil {
			writeError(w, 400, "bad_request", err.Error())
			return
		}
		result, err := deps.ResourceSvc.CreateUnit(r.Context(), requestActor(r), req)
		if err != nil {
			resourceError(w, err)
			return
		}
		writeJSON(w, http.StatusCreated, result)
	}
}

func handleResourceState(deps *Dependencies) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			ExpectedVersion int                `json:"expected_version"`
			State           resource.UnitState `json:"state"`
			Reason          string             `json:"reason"`
		}
		if err := decodeJSON(r, &req); err != nil {
			writeError(w, 400, "bad_request", err.Error())
			return
		}
		err := deps.ResourceSvc.SetUnitState(r.Context(), requestActor(r), chi.URLParam(r, "id"), req.ExpectedVersion, req.State, req.Reason)
		if err != nil {
			resourceError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"status": "updated"})
	}
}

func handleCreateResourceWindow(deps *Dependencies) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			ResourceID          string `json:"resource_id"`
			StartsAt            string `json:"starts_at"`
			EndsAt              string `json:"ends_at"`
			Capacity            int    `json:"capacity"`
			RequiredSupervisors int    `json:"required_supervisors"`
		}
		if err := decodeJSON(r, &req); err != nil {
			writeError(w, 400, "bad_request", err.Error())
			return
		}
		starts, err := time.Parse(time.RFC3339, req.StartsAt)
		if err != nil {
			resourceError(w, err)
			return
		}
		ends, err := time.Parse(time.RFC3339, req.EndsAt)
		if err != nil {
			resourceError(w, err)
			return
		}
		result, err := deps.ResourceSvc.CreateWindow(r.Context(), requestActor(r), resource.ResourceWindow{ResourceID: req.ResourceID, StartsAt: starts, EndsAt: ends, Capacity: req.Capacity, RequiredSupervisors: req.RequiredSupervisors})
		if err != nil {
			resourceError(w, err)
			return
		}
		writeJSON(w, http.StatusCreated, result)
	}
}

func handleListResourceWindows(deps *Dependencies) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		page, pageSize := parsePage(r)
		items, total, err := deps.ResourceSvc.ListWindows(r.Context(), requestActor(r), r.URL.Query().Get("resource_id"), resource.WindowState(r.URL.Query().Get("state")), page, pageSize)
		if err != nil {
			resourceError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, paginate(items, page, pageSize, total))
	}
}

func handleLockResourceWindow(deps *Dependencies) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			ResourceID      string `json:"resource_id"`
			CohortID        string `json:"cohort_id"`
			PlanVersion     int    `json:"plan_version"`
			ExpectedVersion int    `json:"expected_version"`
			Priority        int    `json:"priority"`
			Participants    int    `json:"participants"`
			Supervisors     int    `json:"supervisors"`
			LeaseSeconds    int    `json:"lease_seconds"`
		}
		if err := decodeJSON(r, &req); err != nil {
			writeError(w, 400, "bad_request", err.Error())
			return
		}
		result, err := deps.ResourceSvc.LockWindow(r.Context(), requestActor(r), resource.Reservation{WindowID: chi.URLParam(r, "id"), ResourceID: req.ResourceID, CohortID: req.CohortID, PlanVersion: req.PlanVersion, Priority: req.Priority, Participants: req.Participants, Supervisors: req.Supervisors}, req.ExpectedVersion, time.Duration(req.LeaseSeconds)*time.Second)
		if err != nil {
			resourceError(w, err)
			return
		}
		writeJSON(w, http.StatusCreated, result)
	}
}

func handleCancelReservation(deps *Dependencies) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Reason string `json:"reason"`
		}
		if err := decodeJSON(r, &req); err != nil {
			writeError(w, 400, "bad_request", err.Error())
			return
		}
		if err := deps.ResourceSvc.CancelReservation(r.Context(), requestActor(r), chi.URLParam(r, "id"), req.Reason); err != nil {
			resourceError(w, err)
			return
		}
		writeJSON(w, 200, map[string]string{"status": "cancelled"})
	}
}

func handleCreateCompensation(deps *Dependencies) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req resource.CompensationAction
		if err := decodeJSON(r, &req); err != nil {
			writeError(w, 400, "bad_request", err.Error())
			return
		}
		result, err := deps.ResourceSvc.CreateCompensation(r.Context(), requestActor(r), req)
		if err != nil {
			resourceError(w, err)
			return
		}
		writeJSON(w, 201, result)
	}
}
func handleSubmitAssessment(deps *Dependencies) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req resource.AssessmentRecord
		if err := decodeJSON(r, &req); err != nil {
			writeError(w, 400, "bad_request", err.Error())
			return
		}
		result, err := deps.ResourceSvc.SubmitAssessment(r.Context(), requestActor(r), req)
		if err != nil {
			resourceError(w, err)
			return
		}
		writeJSON(w, 201, result)
	}
}
func handleIssueRelease(deps *Dependencies) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req resource.ReleaseDecision
		if err := decodeJSON(r, &req); err != nil {
			writeError(w, 400, "bad_request", err.Error())
			return
		}
		result, err := deps.ResourceSvc.IssueRelease(r.Context(), requestActor(r), req)
		if err != nil {
			resourceError(w, err)
			return
		}
		writeJSON(w, 201, result)
	}
}

var _ = strconv.Itoa
