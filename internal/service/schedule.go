package service

import (
	"context"
	"errors"
	"fmt"
	"time"

	"skillflow/internal/domain"
	"skillflow/internal/logging"
	"skillflow/internal/retry"
)

type ScheduleService struct {
	cohortRepo    CohortRepository
	operationRepo OperationRepository
	idGen         *IDGen
	clock         domain.Clock
	claimTimeout  time.Duration
	maxRetries    int
	burier        DeadLetterBurier
	retryPolicy   *retry.Policy
	logger        *logging.Logger
}

func NewScheduleService(
	cohortRepo CohortRepository,
	operationRepo OperationRepository,
	idGen *IDGen,
	clock domain.Clock,
	claimTimeout time.Duration,
	maxRetries int,
	logger *logging.Logger,
) *ScheduleService {
	return &ScheduleService{
		cohortRepo:    cohortRepo,
		operationRepo: operationRepo,
		idGen:         idGen,
		clock:         clock,
		claimTimeout:  claimTimeout,
		maxRetries:    maxRetries,
		logger:        logger,
	}
}

// WithDeadLetter injects a dead-letter burier so operations that exhaust their
// retries are recorded as permanent failures instead of being silently dropped.
func (s *ScheduleService) WithDeadLetter(b DeadLetterBurier) *ScheduleService {
	s.burier = b
	return s
}

// WithRetryPolicy injects a backoff policy applied when a reclaimed operation is
// repended, so it is not immediately claimable again.
func (s *ScheduleService) WithRetryPolicy(p *retry.Policy) *ScheduleService {
	s.retryPolicy = p
	return s
}

func (s *ScheduleService) SchedulePending(ctx context.Context) (int, error) {
	queued, err := s.cohortRepo.ListByStatus(ctx, domain.CohortStatusQueued)
	if err != nil {
		return 0, fmt.Errorf("list queued cohorts: %w", err)
	}
	now := s.clock.Now()
	created := 0
	for _, cohort := range queued {
		existing, _ := s.operationRepo.ListByCohort(ctx, cohort.ID)
		hasActive := false
		for _, t := range existing {
			if t.Status == domain.OperationStatusPending || t.Status == domain.OperationStatusClaimed {
				hasActive = true
				break
			}
		}
		if hasActive {
			continue
		}
		operation := domain.NewExecutionOperation(s.idGen.OperationID(), cohort.ID, now)
		if err := s.operationRepo.Insert(ctx, operation); err != nil {
			return created, fmt.Errorf("operation insert: %w", err)
		}
		if err := s.cohortRepo.UpdateStatus(ctx, cohort.ID, domain.CohortStatusAssigned, now); err != nil {
			return created, fmt.Errorf("cohort status update: %w", err)
		}
		created++
	}
	return created, nil
}

func (s *ScheduleService) AssignOperation(ctx context.Context, assignee string) (*domain.ExecutionOperation, error) {
	now := s.clock.Now()
	operation, err := s.operationRepo.ClaimNext(ctx, assignee, s.claimTimeout, now)
	if err != nil {
		return nil, fmt.Errorf("claim next operation: %w", err)
	}
	if operation == nil {
		return nil, nil
	}
	if err := s.cohortRepo.UpdateStatus(ctx, operation.CohortID, domain.CohortStatusProcessing, now); err != nil {
		if !errors.Is(err, domain.ErrCohortNotFound) {
			return nil, fmt.Errorf("cohort status to processing: %w", err)
		}
	}
	return operation, nil
}

func (s *ScheduleService) ReclaimExpired(ctx context.Context) ([]domain.ExecutionOperation, error) {
	now := s.clock.Now()
	expired, err := s.operationRepo.ListExpired(ctx, now)
	if err != nil {
		return nil, fmt.Errorf("list expired operations: %w", err)
	}
	var reclaimed []domain.ExecutionOperation
	for _, operation := range expired {
		if err := operation.Reclaim(now); err != nil {
			s.logger.Warn().Str("operation_id", operation.ID).Err(err).Msg("failed to reclaim operation")
			continue
		}
		// An operation that has reached the retry limit is buried (recorded as a
		// permanent failure) instead of repended, so its lifecycle terminates and
		// the failure is preserved as evidence. AttemptCount is advanced on claim,
		// so exhaustion is reached the moment it meets maxRetries — consistent with
		// the callback service. The >= guard also covers any count that overshoots,
		// so a restarted or overshot operation is never silently repended past its
		// limit (which previously deferred the dead-letter threshold by one round
		// and lost the failure record).
		if operation.AttemptCount >= s.maxRetries {
			if err := operation.Fail("max retries exceeded", now); err != nil {
				continue
			}
			if err := s.operationRepo.Update(ctx, &operation); err != nil {
				continue
			}
			if s.burier != nil {
				if bErr := s.burier.Bury(ctx, "operation", operation.ID, "max retries exceeded", operation.AttemptCount); bErr != nil {
					s.logger.Error().Str("operation_id", operation.ID).Err(bErr).Msg("failed to bury exhausted operation")
				}
			}
			reclaimed = append(reclaimed, operation)
			continue
		}
		if err := operation.Repending(now); err != nil {
			continue
		}
		if s.retryPolicy != nil {
			nextRetry := now.Add(s.retryPolicy.NextBackoff(operation.AttemptCount))
			operation.ScheduleNextRetry(&nextRetry)
		}
		if err := s.operationRepo.Update(ctx, &operation); err != nil {
			continue
		}
		if err := s.cohortRepo.UpdateStatus(ctx, operation.CohortID, domain.CohortStatusQueued, now); err != nil {
			if !errors.Is(err, domain.ErrCohortNotFound) {
				continue
			}
		}
		reclaimed = append(reclaimed, operation)
	}
	return reclaimed, nil
}

func (s *ScheduleService) CompleteOperation(ctx context.Context, operationID, result string) (*domain.ExecutionOperation, error) {
	now := s.clock.Now()
	operation, err := s.operationRepo.GetByID(ctx, operationID)
	if err != nil {
		return nil, fmt.Errorf("get operation: %w", err)
	}
	if operation.IsLeaseExpired(now) {
		return nil, fmt.Errorf("%w: operation %s", domain.ErrLeaseExpired, operationID)
	}
	if err := operation.Complete(result, now); err != nil {
		return nil, fmt.Errorf("operation complete: %w", err)
	}
	if err := s.operationRepo.Update(ctx, operation); err != nil {
		return nil, fmt.Errorf("operation update: %w", err)
	}
	return operation, nil
}

func (s *ScheduleService) GetOperation(ctx context.Context, id string) (*domain.ExecutionOperation, error) {
	return s.operationRepo.GetByID(ctx, id)
}

func (s *ScheduleService) ListOperations(ctx context.Context, status domain.OperationStatus, page, pageSize int) ([]domain.ExecutionOperation, int, error) {
	return s.operationRepo.ListByStatus(ctx, status, page, pageSize)
}

func (s *ScheduleService) CountOperations(ctx context.Context, status domain.OperationStatus) (int, error) {
	return s.operationRepo.CountByStatus(ctx, status)
}
