package domain

import (
	"fmt"
	"time"
)

type FailureStatus string

const (
	FailureStatusDeadLetter         FailureStatus = "dead_letter"
	FailureStatusManualRetryPending FailureStatus = "manual_retry_pending"
	FailureStatusRetried            FailureStatus = "retried"
)

type PermanentFailure struct {
	ID         string
	EntityType string
	EntityID   string
	LastError  string
	Attempts   int
	FailedAt   time.Time
	Status     FailureStatus
	CreatedAt  time.Time
	UpdatedAt  time.Time
}

func (f *PermanentFailure) IsTerminal() bool {
	return f.Status == FailureStatusRetried
}

func (f *PermanentFailure) MarkManualRetry(now time.Time) {
	f.Status = FailureStatusManualRetryPending
	f.UpdatedAt = now
}

func (f *PermanentFailure) MarkRetried(now time.Time) {
	f.Status = FailureStatusRetried
	f.UpdatedAt = now
}

func (f *PermanentFailure) Validate() error {
	if f.ID == "" {
		return fmt.Errorf("%w: failure id is empty", ErrValidationFailed)
	}
	if f.EntityType == "" || f.EntityID == "" {
		return fmt.Errorf("%w: entity type and id are required", ErrValidationFailed)
	}
	return nil
}

func NewPermanentFailure(id, entityType, entityID, lastError string, attempts int, now time.Time) *PermanentFailure {
	return &PermanentFailure{
		ID:         id,
		EntityType: entityType,
		EntityID:   entityID,
		LastError:  lastError,
		Attempts:   attempts,
		FailedAt:   now,
		Status:     FailureStatusDeadLetter,
		CreatedAt:  now,
		UpdatedAt:  now,
	}
}
