package service

import (
	"context"
	"fmt"
	"time"

	"skillflow/internal/domain"
)

type CapacityService struct {
	capacityRepo CapacityRepository
	cohortRepo   CohortRepository
	clock        domain.Clock
	dailyLimit   int
	maxQueue     int
}

func NewCapacityService(
	capacityRepo CapacityRepository,
	cohortRepo CohortRepository,
	clock domain.Clock,
	dailyLimit int,
	maxQueue int,
) *CapacityService {
	return &CapacityService{
		capacityRepo: capacityRepo,
		cohortRepo:   cohortRepo,
		clock:        clock,
		dailyLimit:   dailyLimit,
		maxQueue:     maxQueue,
	}
}

func (s *CapacityService) CheckAndAdmit(ctx context.Context, cohortID string, priority domain.Priority) (*domain.CapacityResult, error) {
	now := s.clock.Now()
	dateKey := domain.DateKey(now)
	usage, err := s.capacityRepo.Get(ctx, dateKey)
	if err != nil {
		return nil, fmt.Errorf("capacity get: %w", err)
	}
	usage.Limit = s.dailyLimit
	if usage.CanAdmit() {
		if err := s.capacityRepo.IncrementUsed(ctx, dateKey); err != nil {
			return nil, fmt.Errorf("capacity increment used: %w", err)
		}
		if err := s.cohortRepo.UpdateStatus(ctx, cohortID, domain.CohortStatusQueued, now); err != nil {
			return nil, fmt.Errorf("cohort to queued: %w", err)
		}
		return &domain.CapacityResult{
			Decision: domain.CapacityDecisionAdmitted,
		}, nil
	}
	if usage.CanQueue(s.maxQueue) {
		if err := s.capacityRepo.IncrementQueued(ctx, dateKey); err != nil {
			return nil, fmt.Errorf("capacity increment queued: %w", err)
		}
		return &domain.CapacityResult{
			Decision: domain.CapacityDecisionQueued,
			Reason:   fmt.Sprintf("daily limit %d reached, queued at position %d", s.dailyLimit, usage.Queued+1),
			Position: usage.Queued + 1,
		}, nil
	}
	return &domain.CapacityResult{
		Decision: domain.CapacityDecisionRejected,
		Reason:   fmt.Sprintf("daily limit %d reached and queue full (%d)", s.dailyLimit, s.maxQueue),
	}, nil
}

func (s *CapacityService) ProcessQueue(ctx context.Context) (int, error) {
	now := s.clock.Now()
	dateKey := domain.DateKey(now)
	usage, err := s.capacityRepo.Get(ctx, dateKey)
	if err != nil {
		return 0, fmt.Errorf("capacity get: %w", err)
	}
	usage.Limit = s.dailyLimit
	admitted := 0
	for usage.CanAdmit() && usage.Queued > 0 {
		usage.DequeueToAdmit()
		if err := s.capacityRepo.DecrementQueued(ctx, dateKey); err != nil {
			return admitted, fmt.Errorf("capacity decrement queued: %w", err)
		}
		if err := s.capacityRepo.IncrementUsed(ctx, dateKey); err != nil {
			return admitted, fmt.Errorf("capacity increment used: %w", err)
		}
		admitted++
		usage.Used++
		usage.Queued--
	}
	return admitted, nil
}

func (s *CapacityService) GetUsage(ctx context.Context) (*domain.CapacityUsage, error) {
	now := s.clock.Now()
	dateKey := domain.DateKey(now)
	usage, err := s.capacityRepo.Get(ctx, dateKey)
	if err != nil {
		return nil, fmt.Errorf("capacity get: %w", err)
	}
	usage.Limit = s.dailyLimit
	return usage, nil
}

func (s *CapacityService) AdmitQueuedCohort(ctx context.Context, cohortID string) error {
	now := s.clock.Now()
	dateKey := domain.DateKey(now)
	usage, err := s.capacityRepo.Get(ctx, dateKey)
	if err != nil {
		return fmt.Errorf("capacity get: %w", err)
	}
	usage.Limit = s.dailyLimit
	if !usage.CanAdmit() {
		return fmt.Errorf("%w: no available capacity", domain.ErrCapacityExceeded)
	}
	if err := s.capacityRepo.DecrementQueued(ctx, dateKey); err != nil {
		return fmt.Errorf("capacity decrement queued: %w", err)
	}
	if err := s.capacityRepo.IncrementUsed(ctx, dateKey); err != nil {
		return fmt.Errorf("capacity increment used: %w", err)
	}
	if err := s.cohortRepo.UpdateStatus(ctx, cohortID, domain.CohortStatusQueued, now); err != nil {
		return fmt.Errorf("cohort to queued: %w", err)
	}
	return nil
}

var _ = time.Now
