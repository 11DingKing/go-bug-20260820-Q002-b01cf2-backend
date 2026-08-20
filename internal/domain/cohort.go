package domain

import (
	"errors"
	"fmt"
	"time"
)

type Priority string

const (
	PriorityEmergency Priority = "emergency"
	PriorityNormal    Priority = "normal"
	PriorityLow       Priority = "low"
)

func (p Priority) Valid() bool {
	switch p {
	case PriorityEmergency, PriorityNormal, PriorityLow:
		return true
	}
	return false
}

func (p Priority) Weight() int {
	switch p {
	case PriorityEmergency:
		return 100
	case PriorityNormal:
		return 50
	case PriorityLow:
		return 10
	default:
		return 0
	}
}

type CohortStatus string

const (
	CohortStatusReceived   CohortStatus = "received"
	CohortStatusQueued     CohortStatus = "queued"
	CohortStatusAssigned   CohortStatus = "assigned"
	CohortStatusProcessing CohortStatus = "processing"
	CohortStatusVerified   CohortStatus = "verified"
	CohortStatusEntered    CohortStatus = "entered"
	CohortStatusIsolated   CohortStatus = "isolated"
	CohortStatusRejected   CohortStatus = "rejected"
)

var cohortTransitions = map[CohortStatus][]CohortStatus{
	CohortStatusReceived:   {CohortStatusQueued, CohortStatusRejected},
	CohortStatusQueued:     {CohortStatusAssigned, CohortStatusRejected},
	CohortStatusAssigned:   {CohortStatusProcessing, CohortStatusQueued, CohortStatusRejected},
	CohortStatusProcessing: {CohortStatusVerified, CohortStatusIsolated, CohortStatusAssigned},
	CohortStatusVerified:   {CohortStatusEntered, CohortStatusIsolated},
	CohortStatusIsolated:   {CohortStatusReceived},
	CohortStatusEntered:    {},
	CohortStatusRejected:   {},
}

func CanTransition(from, to CohortStatus) bool {
	allowed, ok := cohortTransitions[from]
	if !ok {
		return false
	}
	for _, candidate := range allowed {
		if candidate == to {
			return true
		}
	}
	return false
}

func ValidateTransition(from, to CohortStatus) error {
	if from == to {
		return nil
	}
	if !CanTransition(from, to) {
		return &TransitionError{
			Entity: "cohort",
			From:   string(from),
			To:     string(to),
		}
	}
	return nil
}

type Cohort struct {
	ID               string
	ReporterID       string
	OrganizerCode    string
	ReceiverCode     string
	TrainingSeq      int
	ArrivalSeq       int
	EventTime        time.Time
	ArrivalTime      time.Time
	Priority         Priority
	Status           CohortStatus
	StepCount        int
	IsRerecovery     bool
	OriginalCohortID string
	DataVersion      int
	CreatedAt        time.Time
	UpdatedAt        time.Time
}

func (b *Cohort) Transition(to CohortStatus) error {
	if err := ValidateTransition(b.Status, to); err != nil {
		return err
	}
	b.Status = to
	return nil
}

func (b *Cohort) IsTerminal() bool {
	return b.Status == CohortStatusEntered || b.Status == CohortStatusRejected
}

func (b *Cohort) IsLate(watermark time.Time) bool {
	return b.EventTime.Before(watermark)
}

func (b *Cohort) Validate() error {
	if b.ID == "" {
		return fmt.Errorf("%w: cohort id is empty", ErrValidationFailed)
	}
	if b.ReporterID == "" {
		return fmt.Errorf("%w: reporter id is empty", ErrValidationFailed)
	}
	if b.OrganizerCode == "" {
		return fmt.Errorf("%w: organizer code is empty", ErrValidationFailed)
	}
	if b.ReceiverCode == "" {
		return fmt.Errorf("%w: receiver code is empty", ErrValidationFailed)
	}
	if b.TrainingSeq <= 0 {
		return fmt.Errorf("%w: training seq must be positive", ErrValidationFailed)
	}
	if !b.Priority.Valid() {
		return fmt.Errorf("%w: invalid priority %q", ErrValidationFailed, b.Priority)
	}
	if b.IsRerecovery && b.OriginalCohortID == "" {
		return fmt.Errorf("%w: rerecovery cohort must reference original cohort", ErrValidationFailed)
	}
	return nil
}

func NewCohort(id, reporterID, organizerCode, receiverCode string, trainingSeq, arrivalSeq int, eventTime, arrivalTime time.Time, priority Priority) *Cohort {
	return &Cohort{
		ID:            id,
		ReporterID:    reporterID,
		OrganizerCode: organizerCode,
		ReceiverCode:  receiverCode,
		TrainingSeq:   trainingSeq,
		ArrivalSeq:    arrivalSeq,
		EventTime:     eventTime,
		ArrivalTime:   arrivalTime,
		Priority:      priority,
		Status:        CohortStatusReceived,
		DataVersion:   1,
		CreatedAt:     arrivalTime,
		UpdatedAt:     arrivalTime,
	}
}

var ErrCohortInvalidState = errors.New("cohort is in an invalid state for this operation")
