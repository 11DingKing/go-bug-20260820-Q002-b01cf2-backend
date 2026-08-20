package service

import (
	"context"
	"time"

	"skillflow/internal/domain"
)

type CohortRepository interface {
	Insert(ctx context.Context, b *domain.Cohort) error
	GetByID(ctx context.Context, id string) (*domain.Cohort, error)
	UpdateStatus(ctx context.Context, id string, status domain.CohortStatus, now time.Time) error
	List(ctx context.Context, status domain.CohortStatus, page, pageSize int) ([]domain.Cohort, int, error)
	ListByStatus(ctx context.Context, status domain.CohortStatus) ([]domain.Cohort, error)
	ListPendingReschedule(ctx context.Context) ([]domain.Cohort, error)
	GetByTrainingSeq(ctx context.Context, seq int) (*domain.Cohort, error)
	CountByStatus(ctx context.Context, status domain.CohortStatus) (int, error)
}

type StepRepository interface {
	Insert(ctx context.Context, d *domain.Step) error
	GetByID(ctx context.Context, id string) (*domain.Step, error)
	ListByCohort(ctx context.Context, cohortID string) ([]domain.Step, error)
	UpdateStatus(ctx context.Context, id string, status domain.StepStatus, parsedAt *time.Time) error
}

type OperationRepository interface {
	Insert(ctx context.Context, t *domain.ExecutionOperation) error
	GetByID(ctx context.Context, id string) (*domain.ExecutionOperation, error)
	ClaimNext(ctx context.Context, assignee string, leaseDuration time.Duration, now time.Time) (*domain.ExecutionOperation, error)
	Update(ctx context.Context, t *domain.ExecutionOperation) error
	ListExpired(ctx context.Context, now time.Time) ([]domain.ExecutionOperation, error)
	ListByStatus(ctx context.Context, status domain.OperationStatus, page, pageSize int) ([]domain.ExecutionOperation, int, error)
	ListByCohort(ctx context.Context, cohortID string) ([]domain.ExecutionOperation, error)
	CountByStatus(ctx context.Context, status domain.OperationStatus) (int, error)
}

type QualificationRepository interface {
	Insert(ctx context.Context, e *domain.QualificationEntry) error
	GetByID(ctx context.Context, id string) (*domain.QualificationEntry, error)
	GetByCohort(ctx context.Context, cohortID string) ([]domain.QualificationEntry, error)
	List(ctx context.Context, page, pageSize int) ([]domain.QualificationEntry, int, error)
	Count(ctx context.Context) (int, error)
	MaxEntrySeq(ctx context.Context) (int, error)
}

type IncidentRepository interface {
	Insert(ctx context.Context, q *domain.IsolatedPart) error
	GetByID(ctx context.Context, id string) (*domain.IsolatedPart, error)
	List(ctx context.Context, status domain.IncidentStatus, page, pageSize int) ([]domain.IsolatedPart, int, error)
	Update(ctx context.Context, q *domain.IsolatedPart) error
	ListByCohort(ctx context.Context, cohortID string) ([]domain.IsolatedPart, error)
}

type CallbackRepository interface {
	Insert(ctx context.Context, c *domain.CallbackReceipt) error
	GetByID(ctx context.Context, id string) (*domain.CallbackReceipt, error)
	ListPendingRetry(ctx context.Context, now time.Time) ([]domain.CallbackReceipt, error)
	Update(ctx context.Context, c *domain.CallbackReceipt) error
	List(ctx context.Context, status domain.CallbackStatus, page, pageSize int) ([]domain.CallbackReceipt, int, error)
	ExistsForCohort(ctx context.Context, cohortID string, targetType domain.CallbackTargetType) (bool, error)
}

type CapacityRepository interface {
	Get(ctx context.Context, dateKey string) (*domain.CapacityUsage, error)
	Upsert(ctx context.Context, usage *domain.CapacityUsage) error
	IncrementUsed(ctx context.Context, dateKey string) error
	DecrementQueued(ctx context.Context, dateKey string) error
	IncrementQueued(ctx context.Context, dateKey string) error
}

type FailureRepository interface {
	Insert(ctx context.Context, f *domain.PermanentFailure) error
	GetByID(ctx context.Context, id string) (*domain.PermanentFailure, error)
	List(ctx context.Context, status domain.FailureStatus, page, pageSize int) ([]domain.PermanentFailure, int, error)
	UpdateStatus(ctx context.Context, id string, status domain.FailureStatus, now time.Time) error
}

type ShardManifestRepository interface {
	Insert(ctx context.Context, m *domain.ShardManifestRecord) error
	GetByID(ctx context.Context, shardID string) (*domain.ShardManifestRecord, error)
	ListByDate(ctx context.Context, dateKey string) ([]domain.ShardManifestRecord, error)
	UpdateStatus(ctx context.Context, shardID string, status string, sealedAt *time.Time) error
}

type IDGenerator interface {
	NewID() string
	NewULID() string
}

type Clock interface {
	Now() time.Time
}
