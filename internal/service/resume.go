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
	claimed, _, err := s.operationRepo.ListByStatus(ctx, domain.OperationStatusClaimed, 1, 1000)
	if err != nil {
		return nil, fmt.Errorf("list claimed operations: %w", err)
	}
	now := s.clock.Now()
	for _, operation := range claimed {
		if operation.IsLeaseExpired(now) {
			if err := operation.Reclaim(now); err != nil {
				s.logger.Warn().Str("operation_id", operation.ID).Err(err).
					Msg("failed to reclaim operation on resume")
				continue
			}
			if err := operation.Repending(now); err != nil {
				continue
			}
			if err := s.operationRepo.Update(ctx, &operation); err != nil {
				continue
			}
			report.RependedOperations++
		}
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
