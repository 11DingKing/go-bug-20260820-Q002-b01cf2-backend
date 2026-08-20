package http

import (
	"github.com/go-chi/chi/v5"

	"skillflow/internal/logging"
)

func mountRoutes(r *chi.Mux, deps *Dependencies, logger *logging.Logger) {
	r.Route("/api", func(r chi.Router) {
		r.Route("/cohorts", func(r chi.Router) {
			r.Post("/", handleSubmitTraining(deps))
			r.Get("/", handleListCohorts(deps))
			r.Get("/{id}", handleGetCohort(deps))
		})
		r.Route("/operations", func(r chi.Router) {
			r.Get("/", handleListOperations(deps))
			r.Get("/{id}", handleGetOperation(deps))
			r.Post("/claim", handleClaimOperation(deps))
			r.Post("/{id}/complete", handleCompleteOperation(deps))
		})
		r.Route("/qualification", func(r chi.Router) {
			r.Get("/", handleListQualification(deps))
			r.Get("/{id}", handleGetQualification(deps))
		})
		r.Route("/incident", func(r chi.Router) {
			r.Get("/", handleListIncident(deps))
			r.Get("/{id}", handleGetIncident(deps))
			r.Post("/{id}/rerecovery", handleRerecovery(deps))
		})
		r.Route("/callbacks", func(r chi.Router) {
			r.Get("/", handleListCallbacks(deps))
			r.Get("/{id}", handleGetCallback(deps))
			r.Post("/{id}/retry", handleRetryCallback(deps))
		})
		r.Route("/failures", func(r chi.Router) {
			r.Get("/", handleListFailures(deps))
			r.Get("/{id}", handleGetFailure(deps))
			r.Post("/{id}/retry", handleRetryFailure(deps))
		})
		r.Route("/deadletters", func(r chi.Router) {
			r.Get("/", handleListDeadLetters(deps))
			r.Get("/{id}", handleGetDeadLetter(deps))
			r.Post("/{id}/requeue", handleRequeueDeadLetter(deps))
		})
		r.Get("/audit", handleListAudit(deps))
		r.Get("/capacity", handleGetCapacity(deps))
		r.Get("/stats", handleGetStats(deps))
		r.Get("/shards/verify", handleVerifyShards(deps))
		if deps.ResourceSvc != nil {
			mountResourceRoutes(r, deps)
		}
	})
	r.Get("/healthz", handleHealthz(deps))
	r.Get("/readyz", handleReadyz(deps))
}
