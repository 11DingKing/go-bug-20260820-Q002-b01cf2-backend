package domain

import (
	"fmt"
	"time"
)

type AuditAction string

const (
	AuditActionCohortSubmitted    AuditAction = "cohort_submitted"
	AuditActionOperationAssigned  AuditAction = "operation_assigned"
	AuditActionOperationClaimed   AuditAction = "operation_claimed"
	AuditActionOperationCompleted AuditAction = "operation_completed"
	AuditActionOperationReclaimed AuditAction = "operation_reclaimed"
	AuditActionCohortEntered      AuditAction = "cohort_entered"
	AuditActionPartIsolated       AuditAction = "part_isolated"
	AuditActionCallbackSent       AuditAction = "callback_sent"
	AuditActionRerecovery         AuditAction = "rerecovery_submitted"
	AuditActionCapacityQueued     AuditAction = "capacity_queued"
	AuditActionCapacityRejected   AuditAction = "capacity_rejected"
	AuditActionManualRetry        AuditAction = "manual_retry"
)

type AuditRecord struct {
	ID         string
	Actor      string
	Action     AuditAction
	EntityType string
	EntityID   string
	Details    string
	OccurredAt time.Time
	CreatedAt  time.Time
}

func (r *AuditRecord) Validate() error {
	if r.ID == "" {
		return fmt.Errorf("%w: audit id is empty", ErrValidationFailed)
	}
	if r.Actor == "" {
		return fmt.Errorf("%w: actor is empty", ErrValidationFailed)
	}
	if r.Action == "" {
		return fmt.Errorf("%w: action is empty", ErrValidationFailed)
	}
	return nil
}

type AuditQuery struct {
	Actor      string
	Action     AuditAction
	EntityType string
	EntityID   string
	StartTime  *time.Time
	EndTime    *time.Time
	PageSize   int
	Cursor     int
}

func (q *AuditQuery) Normalize() {
	if q.PageSize <= 0 || q.PageSize > 200 {
		q.PageSize = 50
	}
	if q.Cursor < 0 {
		q.Cursor = 0
	}
}

func NewAuditRecord(id, actor string, action AuditAction, entityType, entityID, details string, now time.Time) *AuditRecord {
	return &AuditRecord{
		ID:         id,
		Actor:      actor,
		Action:     action,
		EntityType: entityType,
		EntityID:   entityID,
		Details:    details,
		OccurredAt: now,
		CreatedAt:  now,
	}
}
