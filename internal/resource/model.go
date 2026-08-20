package resource

import (
	"errors"
	"fmt"
	"time"
)

var (
	ErrNotFound          = errors.New("resource record not found")
	ErrConflict          = errors.New("resource window conflict")
	ErrForbidden         = errors.New("resource operation forbidden")
	ErrInvalidTransition = errors.New("invalid resource transition")
	ErrUnsafeRelease     = errors.New("qualification release is not safe")
)

type Role string

const (
	RoleCoordinator Role = "enterprise_coordinator"
	RoleOrganizer   Role = "training_organizer"
	RoleCustodian   Role = "equipment_custodian"
	RoleAssessor    Role = "field_assessor"
	RoleSupervisor  Role = "safety_supervisor"
	RoleRecovery    Role = "recovery_admin"
)

type Actor struct {
	ID           string `json:"id"`
	Role         Role   `json:"role"`
	Organization string `json:"organization"`
}

func (a Actor) Validate() error {
	if a.ID == "" || a.Organization == "" {
		return fmt.Errorf("%w: actor identity is incomplete", ErrForbidden)
	}
	switch a.Role {
	case RoleCoordinator, RoleOrganizer, RoleCustodian, RoleAssessor, RoleSupervisor, RoleRecovery:
		return nil
	default:
		return fmt.Errorf("%w: unknown role %q", ErrForbidden, a.Role)
	}
}

type UnitState string

const (
	UnitActive      UnitState = "active"
	UnitUnavailable UnitState = "unavailable"
	UnitIsolated    UnitState = "isolated"
)

type ResourceUnit struct {
	ID                 string    `json:"id"`
	Name               string    `json:"name"`
	FacilityCode       string    `json:"facility_code"`
	CapabilityTags     string    `json:"capability_tags"`
	Capacity           int       `json:"capacity"`
	SupervisorCapacity int       `json:"supervisor_capacity"`
	State              UnitState `json:"state"`
	StateReason        string    `json:"state_reason,omitempty"`
	Version            int       `json:"version"`
	CreatedAt          time.Time `json:"created_at"`
	UpdatedAt          time.Time `json:"updated_at"`
}

func (u ResourceUnit) Validate() error {
	if u.ID == "" || u.Name == "" || u.FacilityCode == "" {
		return fmt.Errorf("resource unit identity is incomplete")
	}
	if u.Capacity < 1 || u.SupervisorCapacity < 1 {
		return fmt.Errorf("resource unit capacities must be positive")
	}
	return nil
}

type WindowState string

const (
	WindowOpen      WindowState = "open"
	WindowLocked    WindowState = "locked"
	WindowExecuting WindowState = "executing"
	WindowCompleted WindowState = "completed"
	WindowCancelled WindowState = "cancelled"
	WindowPreempted WindowState = "preempted"
)

type ResourceWindow struct {
	ID                  string      `json:"id"`
	ResourceID          string      `json:"resource_id"`
	StartsAt            time.Time   `json:"starts_at"`
	EndsAt              time.Time   `json:"ends_at"`
	Capacity            int         `json:"capacity"`
	RequiredSupervisors int         `json:"required_supervisors"`
	State               WindowState `json:"state"`
	Version             int         `json:"version"`
	CreatedBy           string      `json:"created_by"`
	CreatedAt           time.Time   `json:"created_at"`
	UpdatedAt           time.Time   `json:"updated_at"`
}

func (w ResourceWindow) Validate() error {
	if w.ID == "" || w.ResourceID == "" || !w.EndsAt.After(w.StartsAt) {
		return fmt.Errorf("resource window identity or interval is invalid")
	}
	if w.Capacity < 1 || w.RequiredSupervisors < 1 {
		return fmt.Errorf("resource window capacities must be positive")
	}
	return nil
}

type ReservationState string

const (
	ReservationLocked    ReservationState = "locked"
	ReservationExecuting ReservationState = "executing"
	ReservationCompleted ReservationState = "completed"
	ReservationCancelled ReservationState = "cancelled"
	ReservationPreempted ReservationState = "preempted"
)

type Reservation struct {
	ID             string           `json:"id"`
	WindowID       string           `json:"window_id"`
	ResourceID     string           `json:"resource_id"`
	CohortID       string           `json:"cohort_id"`
	PlanVersion    int              `json:"plan_version"`
	Priority       int              `json:"priority"`
	Participants   int              `json:"participants"`
	Supervisors    int              `json:"supervisors"`
	State          ReservationState `json:"state"`
	LeaseOwner     string           `json:"lease_owner"`
	LeaseExpiresAt time.Time        `json:"lease_expires_at"`
	CancelReason   string           `json:"cancel_reason,omitempty"`
	CreatedAt      time.Time        `json:"created_at"`
	UpdatedAt      time.Time        `json:"updated_at"`
}

func (r Reservation) Validate() error {
	if r.ID == "" || r.WindowID == "" || r.ResourceID == "" || r.CohortID == "" {
		return fmt.Errorf("reservation identity is incomplete")
	}
	if r.PlanVersion < 1 || r.Participants < 1 || r.Supervisors < 1 {
		return fmt.Errorf("reservation plan or capacity is invalid")
	}
	return nil
}

type CompensationState string

const (
	CompensationPending   CompensationState = "pending"
	CompensationRunning   CompensationState = "running"
	CompensationCompleted CompensationState = "completed"
	CompensationFailed    CompensationState = "failed"
)

type CompensationAction struct {
	ID             string            `json:"id"`
	CohortID       string            `json:"cohort_id"`
	ReservationID  string            `json:"reservation_id"`
	Reason         string            `json:"reason"`
	ResumeFromStep string            `json:"resume_from_step"`
	State          CompensationState `json:"state"`
	AttemptCount   int               `json:"attempt_count"`
	NextAttemptAt  *time.Time        `json:"next_attempt_at,omitempty"`
	LastError      string            `json:"last_error,omitempty"`
	CreatedBy      string            `json:"created_by"`
	CreatedAt      time.Time         `json:"created_at"`
	UpdatedAt      time.Time         `json:"updated_at"`
}

type AssessmentRecord struct {
	ID             string    `json:"id"`
	CohortID       string    `json:"cohort_id"`
	ReservationID  string    `json:"reservation_id"`
	AssessorID     string    `json:"assessor_id"`
	Qualification  string    `json:"qualification"`
	Witnessed      bool      `json:"witnessed"`
	Passed         bool      `json:"passed"`
	EvidenceDigest string    `json:"evidence_digest"`
	SubmittedAt    time.Time `json:"submitted_at"`
}

type ReleaseState string

const (
	ReleaseGranted  ReleaseState = "granted"
	ReleaseRejected ReleaseState = "rejected"
)

type ReleaseDecision struct {
	ID            string       `json:"id"`
	CohortID      string       `json:"cohort_id"`
	CoordinatorID string       `json:"coordinator_id"`
	State         ReleaseState `json:"state"`
	Reason        string       `json:"reason"`
	AssessmentID  string       `json:"assessment_id"`
	PlanVersion   int          `json:"plan_version"`
	DecidedAt     time.Time    `json:"decided_at"`
}
