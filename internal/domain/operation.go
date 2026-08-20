package domain

import (
	"fmt"
	"time"
)

type OperationStatus string

const (
	OperationStatusPending          OperationStatus = "pending"
	OperationStatusClaimed          OperationStatus = "claimed"
	OperationStatusCompleted        OperationStatus = "completed"
	OperationStatusTimeoutReclaimed OperationStatus = "timeout_reclaimed"
	OperationStatusPreempted        OperationStatus = "preempted"
	OperationStatusFailed           OperationStatus = "failed"
)

var operationTransitions = map[OperationStatus][]OperationStatus{
	OperationStatusPending:          {OperationStatusClaimed},
	OperationStatusClaimed:          {OperationStatusCompleted, OperationStatusTimeoutReclaimed, OperationStatusPreempted, OperationStatusFailed},
	OperationStatusCompleted:        {},
	OperationStatusTimeoutReclaimed: {OperationStatusPending, OperationStatusFailed},
	OperationStatusPreempted:        {OperationStatusPending},
	OperationStatusFailed:           {},
}

func CanTransitionOperation(from, to OperationStatus) bool {
	allowed, ok := operationTransitions[from]
	if !ok {
		return false
	}
	for _, c := range allowed {
		if c == to {
			return true
		}
	}
	return false
}

func ValidateOperationTransition(from, to OperationStatus) error {
	if from == to {
		return nil
	}
	if !CanTransitionOperation(from, to) {
		return &TransitionError{
			Entity: "operation",
			From:   string(from),
			To:     string(to),
		}
	}
	return nil
}

type ExecutionOperation struct {
	ID           string
	CohortID     string
	Assignee     string
	LeaseExpiry  *time.Time
	NextRetryAt  *time.Time
	Status       OperationStatus
	ClaimedAt    *time.Time
	CompletedAt  *time.Time
	Result       string
	AttemptCount int
	Error        string
	CreatedAt    time.Time
	UpdatedAt    time.Time
}

func (t *ExecutionOperation) Claim(assignee string, leaseDuration time.Duration, now time.Time) error {
	if err := ValidateOperationTransition(t.Status, OperationStatusClaimed); err != nil {
		return err
	}
	if t.Status == OperationStatusClaimed && t.Assignee == assignee && t.LeaseExpiry != nil && t.LeaseExpiry.After(now) {
		return fmt.Errorf("%w: operation %s already claimed by %s", ErrOperationAlreadyClaimed, t.ID, assignee)
	}
	t.Status = OperationStatusClaimed
	t.Assignee = assignee
	expiry := now.Add(leaseDuration)
	t.LeaseExpiry = &expiry
	t.ClaimedAt = &now
	t.AttemptCount++
	t.UpdatedAt = now
	return nil
}

func (t *ExecutionOperation) Complete(result string, now time.Time) error {
	if err := ValidateOperationTransition(t.Status, OperationStatusCompleted); err != nil {
		return err
	}
	t.Status = OperationStatusCompleted
	t.Result = result
	t.CompletedAt = &now
	t.UpdatedAt = now
	return nil
}

func (t *ExecutionOperation) Reclaim(now time.Time) error {
	if err := ValidateOperationTransition(t.Status, OperationStatusTimeoutReclaimed); err != nil {
		return err
	}
	t.Status = OperationStatusTimeoutReclaimed
	t.Assignee = ""
	t.LeaseExpiry = nil
	t.UpdatedAt = now
	return nil
}

func (t *ExecutionOperation) Repending(now time.Time) error {
	if err := ValidateOperationTransition(t.Status, OperationStatusPending); err != nil {
		return err
	}
	t.Status = OperationStatusPending
	t.Assignee = ""
	t.LeaseExpiry = nil
	t.UpdatedAt = now
	return nil
}

// ScheduleNextRetry sets the earliest time the operation may be claimed again after
// being repended. A nil nextRetry makes the operation immediately claimable.
func (t *ExecutionOperation) ScheduleNextRetry(nextRetry *time.Time) {
	t.NextRetryAt = nextRetry
}

// IsRetryDue reports whether the operation is eligible for claiming given the
// current time (its next_retry_at has passed or is unset).
func (t *ExecutionOperation) IsRetryDue(now time.Time) bool {
	if t.NextRetryAt == nil {
		return true
	}
	return !t.NextRetryAt.After(now)
}

func (t *ExecutionOperation) Fail(reason string, now time.Time) error {
	if err := ValidateOperationTransition(t.Status, OperationStatusFailed); err != nil {
		return err
	}
	t.Status = OperationStatusFailed
	t.Error = reason
	t.UpdatedAt = now
	return nil
}

func (t *ExecutionOperation) IsLeaseExpired(now time.Time) bool {
	if t.LeaseExpiry == nil {
		return false
	}
	return !t.LeaseExpiry.After(now)
}

func (t *ExecutionOperation) IsTerminal() bool {
	return t.Status == OperationStatusCompleted || t.Status == OperationStatusFailed
}

func NewExecutionOperation(id, cohortID string, now time.Time) *ExecutionOperation {
	return &ExecutionOperation{
		ID:        id,
		CohortID:  cohortID,
		Status:    OperationStatusPending,
		CreatedAt: now,
		UpdatedAt: now,
	}
}
