package domain

import (
	"fmt"
	"time"
)

type IncidentReason string

const (
	IncidentReasonFormatIncomplete IncidentReason = "format_incomplete"
	IncidentReasonMismatched       IncidentReason = "mismatched"
	IncidentReasonChecksumFailed   IncidentReason = "checksum_failed"
	IncidentReasonSerialMissing    IncidentReason = "serial_missing"
)

type IncidentStatus string

const (
	IncidentStatusIsolated          IncidentStatus = "isolated"
	IncidentStatusNotified          IncidentStatus = "notified"
	IncidentStatusRerecoveryAllowed IncidentStatus = "rerecovery_allowed"
	IncidentStatusFixed             IncidentStatus = "fixed"
)

var incidentTransitions = map[IncidentStatus][]IncidentStatus{
	IncidentStatusIsolated:          {IncidentStatusNotified},
	IncidentStatusNotified:          {IncidentStatusRerecoveryAllowed},
	IncidentStatusRerecoveryAllowed: {IncidentStatusFixed},
	IncidentStatusFixed:             {},
}

func CanTransitionIncident(from, to IncidentStatus) bool {
	allowed, ok := incidentTransitions[from]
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

type IsolatedPart struct {
	ID                string
	CohortID          string
	StepID            string
	Reason            IncidentReason
	Detail            string
	Status            IncidentStatus
	OriginalRecordRef string
	NotifiedAt        *time.Time
	RetryCount        int
	CreatedAt         time.Time
	UpdatedAt         time.Time
}

func (q *IsolatedPart) Notify(now time.Time) error {
	if !CanTransitionIncident(q.Status, IncidentStatusNotified) {
		return &TransitionError{Entity: "incident", From: string(q.Status), To: string(IncidentStatusNotified)}
	}
	q.Status = IncidentStatusNotified
	q.NotifiedAt = &now
	q.UpdatedAt = now
	return nil
}

func (q *IsolatedPart) AllowRerecovery(now time.Time) error {
	if !CanTransitionIncident(q.Status, IncidentStatusRerecoveryAllowed) {
		return &TransitionError{Entity: "incident", From: string(q.Status), To: string(IncidentStatusRerecoveryAllowed)}
	}
	q.Status = IncidentStatusRerecoveryAllowed
	q.UpdatedAt = now
	return nil
}

func (q *IsolatedPart) MarkFixed(now time.Time) error {
	if !CanTransitionIncident(q.Status, IncidentStatusFixed) {
		return &TransitionError{Entity: "incident", From: string(q.Status), To: string(IncidentStatusFixed)}
	}
	q.Status = IncidentStatusFixed
	q.RetryCount++
	q.UpdatedAt = now
	return nil
}

func (q *IsolatedPart) IsTerminal() bool {
	return q.Status == IncidentStatusFixed
}

func (q *IsolatedPart) Validate() error {
	if q.ID == "" {
		return fmt.Errorf("%w: incident id is empty", ErrValidationFailed)
	}
	if q.CohortID == "" {
		return fmt.Errorf("%w: cohort id is empty", ErrValidationFailed)
	}
	return nil
}

func NewIsolatedPart(id, cohortID, stepID string, reason IncidentReason, detail string, now time.Time) *IsolatedPart {
	return &IsolatedPart{
		ID:        id,
		CohortID:  cohortID,
		StepID:    stepID,
		Reason:    reason,
		Detail:    detail,
		Status:    IncidentStatusIsolated,
		CreatedAt: now,
		UpdatedAt: now,
	}
}
