package deadletter

import (
	"context"
	"errors"
	"fmt"
	"time"

	"skillflow/internal/domain"
)

// EntityType identifies the kind of business entity that was permanently
// failed. It drives how a requeue resets the source record.
type EntityType string

const (
	EntityCallback  EntityType = "callback"
	EntityOperation EntityType = "operation"
)

// BuryRequest carries the information needed to record a dead letter when an
// entity exhausts its retries.
type BuryRequest struct {
	EntityType EntityType
	EntityID   string
	LastError  string
	Attempts   int
}

// Repository is the persistence boundary the dead-letter service depends on.
// It isolates the service from SQL while supporting the transactional requeue
// that must atomically reset the source entity and advance the failure status.
type Repository interface {
	Insert(ctx context.Context, f *domain.PermanentFailure) error
	GetByID(ctx context.Context, id string) (*domain.PermanentFailure, error)
	GetActiveByEntity(ctx context.Context, entityType, entityID string) (*domain.PermanentFailure, error)
	List(ctx context.Context, status domain.FailureStatus, page, pageSize int) ([]domain.PermanentFailure, int, error)
	Requeue(ctx context.Context, failureID string, entityType string, entityID string, now time.Time) error
}

// IDGenerator produces dead-letter identifiers.
type IDGenerator interface {
	NewID() string
}

// Service manages the dead-letter lifecycle: recording entities whose retries
// have been exhausted (Bury), and resetting them for manual re-send (Requeue).
//
// Business rules:
//   - Bury is idempotent: if an active (non-retried) dead letter already exists
//     for the entity, it is returned without creating a duplicate.
//   - Requeue is transactional: the source entity (callback receipt or operation) is
//     reset to pending and the dead letter is marked manual_retry_pending in one
//     commit; a failure rolls both back.
//   - Terminal (already retried) dead letters cannot be requeued again.
type Service struct {
	repo  Repository
	idGen IDGenerator
	clock domain.Clock
}

// NewService builds a dead-letter Service.
func NewService(repo Repository, idGen IDGenerator, clock domain.Clock) *Service {
	return &Service{repo: repo, idGen: idGen, clock: clock}
}

// Bury records a dead letter for the given request unless an active one already
// exists (dedup). It returns the dead-letter record.
func (s *Service) Bury(ctx context.Context, req BuryRequest) (*domain.PermanentFailure, error) {
	if req.EntityType == "" || req.EntityID == "" {
		return nil, fmt.Errorf("%w: entity type and id are required", domain.ErrValidationFailed)
	}
	existing, err := s.repo.GetActiveByEntity(ctx, string(req.EntityType), req.EntityID)
	if err != nil && !errors.Is(err, domain.ErrPermanentFailure) {
		return nil, fmt.Errorf("deadletter dedup check: %w", err)
	}
	if existing != nil {
		return existing, nil
	}
	now := s.clock.Now()
	failure := domain.NewPermanentFailure(
		s.idGen.NewID(),
		string(req.EntityType),
		req.EntityID,
		req.LastError,
		req.Attempts,
		now,
	)
	if err := failure.Validate(); err != nil {
		return nil, fmt.Errorf("deadletter validate: %w", err)
	}
	if err := s.repo.Insert(ctx, failure); err != nil {
		return nil, fmt.Errorf("deadletter insert: %w", err)
	}
	return failure, nil
}

// Requeue resets the source entity of a dead letter back to pending and marks
// the dead letter as manual_retry_pending, transactionally. This makes the
// record "manually re-sendable" as required. It returns the updated failure.
func (s *Service) Requeue(ctx context.Context, id string) (*domain.PermanentFailure, error) {
	failure, err := s.repo.GetByID(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("deadletter get: %w", err)
	}
	if failure.IsTerminal() {
		return nil, fmt.Errorf("%w: dead letter %s already retried", domain.ErrPermanentFailure, id)
	}
	now := s.clock.Now()
	if err := s.repo.Requeue(ctx, id, failure.EntityType, failure.EntityID, now); err != nil {
		return nil, fmt.Errorf("deadletter requeue tx: %w", err)
	}
	failure.MarkManualRetry(now)
	return failure, nil
}

// List returns a paginated view of dead letters, optionally filtered by status.
func (s *Service) List(ctx context.Context, status domain.FailureStatus, page, pageSize int) ([]domain.PermanentFailure, int, error) {
	return s.repo.List(ctx, status, page, pageSize)
}

// Get returns a single dead letter by id.
func (s *Service) Get(ctx context.Context, id string) (*domain.PermanentFailure, error) {
	return s.repo.GetByID(ctx, id)
}
