package audit

import (
	"context"
	"fmt"

	"skillflow/internal/domain"
)

type Repository interface {
	Insert(ctx context.Context, record *domain.AuditRecord) error
	List(ctx context.Context, query domain.AuditQuery) ([]domain.AuditRecord, int, error)
	GetByID(ctx context.Context, id string) (*domain.AuditRecord, error)
}

type Service struct {
	repo Repository
}

func NewService(repo Repository) *Service {
	return &Service{repo: repo}
}

func (s *Service) Record(ctx context.Context, actor string, action domain.AuditAction, entityType, entityID, details string) error {
	now := domain.SystemClock{}.Now()
	record := domain.NewAuditRecord(
		generateID(),
		actor,
		action,
		entityType,
		entityID,
		details,
		now,
	)
	if err := record.Validate(); err != nil {
		return fmt.Errorf("audit record validate: %w", err)
	}
	if err := s.repo.Insert(ctx, record); err != nil {
		return fmt.Errorf("audit insert: %w", err)
	}
	return nil
}

func (s *Service) Query(ctx context.Context, query domain.AuditQuery) ([]domain.AuditRecord, int, error) {
	query.Normalize()
	records, total, err := s.repo.List(ctx, query)
	if err != nil {
		return nil, 0, fmt.Errorf("audit list: %w", err)
	}
	return records, total, nil
}

func (s *Service) Get(ctx context.Context, id string) (*domain.AuditRecord, error) {
	record, err := s.repo.GetByID(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("audit get: %w", err)
	}
	return record, nil
}
