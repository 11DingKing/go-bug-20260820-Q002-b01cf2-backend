package service

import (
	"context"
	"fmt"

	"skillflow/internal/domain"
)

type QualificationService struct {
	repo QualificationRepository
}

func NewQualificationService(repo QualificationRepository) *QualificationService {
	return &QualificationService{repo: repo}
}

func (s *QualificationService) List(ctx context.Context, page, pageSize int) ([]domain.QualificationEntry, int, error) {
	if page < 1 {
		page = 1
	}
	if pageSize <= 0 || pageSize > 500 {
		pageSize = 50
	}
	entries, total, err := s.repo.List(ctx, page, pageSize)
	if err != nil {
		return nil, 0, fmt.Errorf("qualification list: %w", err)
	}
	return entries, total, nil
}

func (s *QualificationService) Get(ctx context.Context, id string) (*domain.QualificationEntry, error) {
	entry, err := s.repo.GetByID(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("qualification get: %w", err)
	}
	return entry, nil
}

func (s *QualificationService) GetByCohort(ctx context.Context, cohortID string) ([]domain.QualificationEntry, error) {
	entries, err := s.repo.GetByCohort(ctx, cohortID)
	if err != nil {
		return nil, fmt.Errorf("qualification get by cohort: %w", err)
	}
	return entries, nil
}

func (s *QualificationService) Count(ctx context.Context) (int, error) {
	count, err := s.repo.Count(ctx)
	if err != nil {
		return 0, fmt.Errorf("qualification count: %w", err)
	}
	return count, nil
}
