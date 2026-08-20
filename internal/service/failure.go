package service

import (
	"context"
	"fmt"
	"time"

	"skillflow/internal/domain"
)

type FailureService struct {
	repo  FailureRepository
	idGen *IDGen
	clock domain.Clock
}

func NewFailureService(repo FailureRepository, idGen *IDGen, clock domain.Clock) *FailureService {
	return &FailureService{repo: repo, idGen: idGen, clock: clock}
}

func (s *FailureService) Record(ctx context.Context, entityType, entityID, lastError string, attempts int) (*domain.PermanentFailure, error) {
	now := s.clock.Now()
	failure := domain.NewPermanentFailure(
		s.idGen.FailureID(), entityType, entityID, lastError, attempts, now,
	)
	if err := failure.Validate(); err != nil {
		return nil, fmt.Errorf("failure validate: %w", err)
	}
	if err := s.repo.Insert(ctx, failure); err != nil {
		return nil, fmt.Errorf("failure insert: %w", err)
	}
	return failure, nil
}

func (s *FailureService) List(ctx context.Context, status domain.FailureStatus, page, pageSize int) ([]domain.PermanentFailure, int, error) {
	return s.repo.List(ctx, status, page, pageSize)
}

func (s *FailureService) Get(ctx context.Context, id string) (*domain.PermanentFailure, error) {
	return s.repo.GetByID(ctx, id)
}

func (s *FailureService) MarkManualRetry(ctx context.Context, id string) (*domain.PermanentFailure, error) {
	failure, err := s.repo.GetByID(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("failure get: %w", err)
	}
	if failure.IsTerminal() {
		return nil, fmt.Errorf("%w: failure already retried", domain.ErrPermanentFailure)
	}
	now := s.clock.Now()
	failure.MarkManualRetry(now)
	if err := s.repo.UpdateStatus(ctx, id, failure.Status, now); err != nil {
		return nil, fmt.Errorf("failure update: %w", err)
	}
	return failure, nil
}

func (s *FailureService) MarkRetried(ctx context.Context, id string) (*domain.PermanentFailure, error) {
	failure, err := s.repo.GetByID(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("failure get: %w", err)
	}
	now := s.clock.Now()
	failure.MarkRetried(now)
	if err := s.repo.UpdateStatus(ctx, id, failure.Status, now); err != nil {
		return nil, fmt.Errorf("failure update: %w", err)
	}
	return failure, nil
}

var _ = time.Now
