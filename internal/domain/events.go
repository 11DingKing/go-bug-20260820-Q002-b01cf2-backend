package domain

import "time"

type DomainEvent struct {
	Type       string
	EntityID   string
	OccurredAt time.Time
	Payload    map[string]any
}

const (
	EventCohortReceived      = "cohort_received"
	EventCohortQueued        = "cohort_queued"
	EventOperationAssigned   = "operation_assigned"
	EventOperationClaimed    = "operation_claimed"
	EventOperationCompleted  = "operation_completed"
	EventOperationReclaimed  = "operation_reclaimed"
	EventCohortEntered       = "cohort_entered"
	EventPartIsolated        = "part_isolated"
	EventCallbackDispatched  = "callback_dispatched"
	EventRerecoverySubmitted = "rerecovery_submitted"
	EventCapacityExceeded    = "capacity_exceeded"
	EventShardCorrupted      = "shard_corrupted"
)

func NewEvent(eventType, entityID string, now time.Time, payload map[string]any) DomainEvent {
	return DomainEvent{
		Type:       eventType,
		EntityID:   entityID,
		OccurredAt: now,
		Payload:    payload,
	}
}
