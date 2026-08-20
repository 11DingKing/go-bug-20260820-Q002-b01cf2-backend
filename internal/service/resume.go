package service

import (
	"context"
	"fmt"
	"time"

	"skillflow/internal/domain"
	"skillflow/internal/logging"
)

type ResumeService struct {
	cohortRepo    CohortRepository
	operationRepo OperationRepository
	ingestSvc     *IngestService
	scheduleSvc   *ScheduleService
	rescheduleSvc *RescheduleService
	clock         domain.Clock
	logger        *logging.Logger
}

func NewResumeService(
	cohortRepo CohortRepository,
	operationRepo OperationRepository,
	ingestSvc *IngestService,
	scheduleSvc *ScheduleService,
	rescheduleSvc *RescheduleService,
	clock domain.Clock,
	logger *logging.Logger,
) *ResumeService {
	return &ResumeService{
		cohortRepo:    cohortRepo,
		operationRepo: operationRepo,
		ingestSvc:     ingestSvc,
		scheduleSvc:   scheduleSvc,
		rescheduleSvc: rescheduleSvc,
		clock:         clock,
		logger:        logger,
	}
}

type ResumeReport struct {
	RecoveredCohorts   int
	RecoveredSeenSet   int
	RependedOperations int
	FailedOperations   int
	RestoredWatermark  time.Time
}

func (s *ResumeService) Recover(ctx context.Context) (*ResumeReport, error) {
	report := &ResumeReport{}
	if err := s.ingestSvc.RecoverSeenCohorts(ctx); err != nil {
		return nil, fmt.Errorf("recover seen cohorts: %w", err)
	}
	report.RecoveredSeenSet = 1
	// Reclaim expired leases through the schedule service so that operations
	// which have exhausted their retries are buried — preserving a permanent
	// failure record as evidence — rather than being silently repended on
	// restart. Sub-threshold operations are repended with backoff, restarting
	// their lifecycle. This keeps restart recovery on the same dead-letter
	// threshold as the running reclaim worker instead of deferring it.
	reclaimed, err := s.scheduleSvc.ReclaimExpired(ctx)
	if err != nil {
		return nil, fmt.Errorf("reclaim expired operations: %w", err)
	}
	for _, operation := range reclaimed {
		if operation.IsTerminal() {
			// Buried as a permanent failure; do not restart its lifecycle.
			continue
		}
		report.RependedOperations++
	}
	failed, _, err := s.operationRepo.ListByStatus(ctx, domain.OperationStatusFailed, 1, 1000)
	if err != nil {
		return nil, fmt.Errorf("list failed operations: %w", err)
	}
	report.FailedOperations = len(failed)
	pendingReschedule, err := s.cohortRepo.ListPendingReschedule(ctx)
	if err != nil {
		return nil, fmt.Errorf("list pending reschedule: %w", err)
	}
	for _, cohort := range pendingReschedule {
		if !s.rescheduleSvc.GetWatermark().IsZero() && cohort.EventTime.After(s.rescheduleSvc.GetWatermark()) {
			s.rescheduleSvc.SetWatermark(cohort.EventTime)
		} else if s.rescheduleSvc.GetWatermark().IsZero() {
			s.rescheduleSvc.SetWatermark(cohort.EventTime)
		}
	}
	report.RestoredWatermark = s.rescheduleSvc.GetWatermark()
	report.RecoveredCohorts = len(pendingReschedule)
	s.logger.Info().
		Int("repended", report.RependedOperations).
		Int("failed", report.FailedOperations).
		Msg("resume recovery complete")
	return report, nil
}
