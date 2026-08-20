package service

import (
	"context"
	"fmt"
	"time"

	"skillflow/internal/domain"
)

type IncidentService struct {
	repo  IncidentRepository
	idGen *IDGen
	clock domain.Clock
}

func NewIncidentService(repo IncidentRepository, idGen *IDGen, clock domain.Clock) *IncidentService {
	return &IncidentService{repo: repo, idGen: idGen, clock: clock}
}

func (s *IncidentService) Isolate(ctx context.Context, cohortID, stepID string, reason domain.IncidentReason, detail string) (*domain.IsolatedPart, error) {
	now := s.clock.Now()
	part := domain.NewIsolatedPart(s.idGen.IncidentID(), cohortID, stepID, reason, detail, now)
	if err := part.Validate(); err != nil {
		return nil, fmt.Errorf("incident validate: %w", err)
	}
	if err := s.repo.Insert(ctx, part); err != nil {
		return nil, fmt.Errorf("incident insert: %w", err)
	}
	return part, nil
}

func (s *IncidentService) Notify(ctx context.Context, id string) (*domain.IsolatedPart, error) {
	part, err := s.repo.GetByID(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("incident get: %w", err)
	}
	now := s.clock.Now()
	if err := part.Notify(now); err != nil {
		return nil, fmt.Errorf("incident notify: %w", err)
	}
	if err := s.repo.Update(ctx, part); err != nil {
		return nil, fmt.Errorf("incident update: %w", err)
	}
	return part, nil
}

func (s *IncidentService) AllowRerecovery(ctx context.Context, id string) (*domain.IsolatedPart, error) {
	part, err := s.repo.GetByID(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("incident get: %w", err)
	}
	now := s.clock.Now()
	if err := part.AllowRerecovery(now); err != nil {
		return nil, fmt.Errorf("incident allow rerecovery: %w", err)
	}
	if err := s.repo.Update(ctx, part); err != nil {
		return nil, fmt.Errorf("incident update: %w", err)
	}
	return part, nil
}

func (s *IncidentService) MarkFixed(ctx context.Context, id string) (*domain.IsolatedPart, error) {
	part, err := s.repo.GetByID(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("incident get: %w", err)
	}
	now := s.clock.Now()
	if err := part.MarkFixed(now); err != nil {
		return nil, fmt.Errorf("incident mark fixed: %w", err)
	}
	if err := s.repo.Update(ctx, part); err != nil {
		return nil, fmt.Errorf("incident update: %w", err)
	}
	return part, nil
}

func (s *IncidentService) List(ctx context.Context, status domain.IncidentStatus, page, pageSize int) ([]domain.IsolatedPart, int, error) {
	return s.repo.List(ctx, status, page, pageSize)
}

func (s *IncidentService) Get(ctx context.Context, id string) (*domain.IsolatedPart, error) {
	return s.repo.GetByID(ctx, id)
}

func (s *IncidentService) ListByCohort(ctx context.Context, cohortID string) ([]domain.IsolatedPart, error) {
	return s.repo.ListByCohort(ctx, cohortID)
}

var _ = time.Now
