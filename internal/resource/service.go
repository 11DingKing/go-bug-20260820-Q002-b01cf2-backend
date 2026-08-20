package resource

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
)

type Auditor interface {
	RecordResourceAction(ctx context.Context, actor Actor, action, entityType, entityID, details string) error
}

type Service struct {
	repo  *Repository
	audit Auditor
	now   func() time.Time
}

func NewService(repo *Repository, audit Auditor) *Service {
	return &Service{repo: repo, audit: audit, now: time.Now}
}

func (s *Service) CreateUnit(ctx context.Context, actor Actor, unit ResourceUnit) (*ResourceUnit, error) {
	if err := requireRole(actor, RoleCustodian); err != nil {
		return nil, err
	}
	now := s.now().UTC()
	unit.ID = newID("unit")
	unit.State = UnitActive
	unit.Version = 1
	unit.CreatedAt = now
	unit.UpdatedAt = now
	if err := unit.Validate(); err != nil {
		return nil, err
	}
	if err := s.repo.CreateUnit(ctx, &unit); err != nil {
		return nil, err
	}
	s.record(ctx, actor, "resource_unit_created", "resource_unit", unit.ID, unit.FacilityCode)
	return &unit, nil
}

func (s *Service) SetUnitState(ctx context.Context, actor Actor, id string, expectedVersion int, state UnitState, reason string) error {
	if actor.Role != RoleCustodian && actor.Role != RoleSupervisor {
		return ErrForbidden
	}
	if reason == "" {
		return fmt.Errorf("state reason is required")
	}
	if err := s.repo.UpdateUnitState(ctx, id, expectedVersion, state, reason, s.now().UTC()); err != nil {
		return err
	}
	s.record(ctx, actor, "resource_unit_state_changed", "resource_unit", id, string(state)+":"+reason)
	return nil
}

func (s *Service) CreateWindow(ctx context.Context, actor Actor, window ResourceWindow) (*ResourceWindow, error) {
	if err := requireRole(actor, RoleCustodian); err != nil {
		return nil, err
	}
	now := s.now().UTC()
	window.ID = newID("window")
	window.State = WindowOpen
	window.Version = 1
	window.CreatedBy = actor.ID
	window.CreatedAt = now
	window.UpdatedAt = now
	if err := window.Validate(); err != nil {
		return nil, err
	}
	if err := s.repo.CreateWindow(ctx, &window); err != nil {
		return nil, err
	}
	s.record(ctx, actor, "resource_window_created", "resource_window", window.ID, window.ResourceID)
	return &window, nil
}

func (s *Service) ListWindows(ctx context.Context, actor Actor, resourceID string, state WindowState, page, pageSize int) ([]ResourceWindow, int, error) {
	if err := actor.Validate(); err != nil {
		return nil, 0, err
	}
	return s.repo.ListWindows(ctx, resourceID, state, page, pageSize)
}

func (s *Service) LockWindow(ctx context.Context, actor Actor, request Reservation, expectedVersion int, lease time.Duration) (*Reservation, error) {
	if err := requireRole(actor, RoleOrganizer); err != nil {
		return nil, err
	}
	if lease <= 0 || lease > 2*time.Hour {
		return nil, fmt.Errorf("lease must be within two hours")
	}
	now := s.now().UTC()
	request.ID = newID("reservation")
	request.State = ReservationLocked
	request.LeaseOwner = actor.ID
	request.LeaseExpiresAt = now.Add(lease)
	request.CreatedAt = now
	request.UpdatedAt = now
	if err := request.Validate(); err != nil {
		return nil, err
	}
	if err := s.repo.LockWindow(ctx, &request, expectedVersion); err != nil {
		return nil, err
	}
	s.record(ctx, actor, "resource_window_locked", "reservation", request.ID, request.WindowID+":"+request.CohortID)
	return &request, nil
}

func (s *Service) CancelReservation(ctx context.Context, actor Actor, id, reason string) error {
	if actor.Role != RoleOrganizer && actor.Role != RoleSupervisor && actor.Role != RoleRecovery {
		return ErrForbidden
	}
	if reason == "" {
		return fmt.Errorf("cancel reason is required")
	}
	if err := s.repo.CancelReservation(ctx, id, reason, s.now().UTC()); err != nil {
		return err
	}
	s.record(ctx, actor, "reservation_cancelled", "reservation", id, reason)
	return nil
}

func (s *Service) CreateCompensation(ctx context.Context, actor Actor, action CompensationAction) (*CompensationAction, error) {
	if actor.Role != RoleOrganizer && actor.Role != RoleSupervisor && actor.Role != RoleRecovery {
		return nil, ErrForbidden
	}
	if action.Reason == "" || action.CohortID == "" {
		return nil, fmt.Errorf("compensation reason and cohort are required")
	}
	now := s.now().UTC()
	action.ID = newID("comp")
	action.State = CompensationPending
	action.CreatedBy = actor.ID
	action.CreatedAt = now
	action.UpdatedAt = now
	if err := s.repo.CreateCompensation(ctx, &action); err != nil {
		return nil, err
	}
	s.record(ctx, actor, "compensation_created", "compensation", action.ID, action.Reason)
	return &action, nil
}

func (s *Service) SubmitAssessment(ctx context.Context, actor Actor, record AssessmentRecord) (*AssessmentRecord, error) {
	if err := requireRole(actor, RoleAssessor); err != nil {
		return nil, err
	}
	if !record.Witnessed || record.Qualification == "" || record.EvidenceDigest == "" {
		return nil, fmt.Errorf("assessment requires qualification, witness and evidence")
	}
	record.ID = newID("assessment")
	record.AssessorID = actor.ID
	record.SubmittedAt = s.now().UTC()
	if err := s.repo.SaveAssessment(ctx, &record); err != nil {
		return nil, err
	}
	s.record(ctx, actor, "assessment_submitted", "assessment", record.ID, record.CohortID)
	return &record, nil
}

func (s *Service) IssueRelease(ctx context.Context, actor Actor, decision ReleaseDecision) (*ReleaseDecision, error) {
	if err := requireRole(actor, RoleCoordinator); err != nil {
		return nil, err
	}
	if decision.CohortID == "" || decision.AssessmentID == "" || decision.PlanVersion < 1 {
		return nil, fmt.Errorf("release basis is incomplete")
	}
	decision.ID = newID("release")
	decision.CoordinatorID = actor.ID
	decision.DecidedAt = s.now().UTC()
	if err := s.repo.IssueRelease(ctx, &decision); err != nil {
		return nil, err
	}
	s.record(ctx, actor, "qualification_release_issued", "release", decision.ID, string(decision.State))
	return &decision, nil
}

func requireRole(actor Actor, role Role) error {
	if err := actor.Validate(); err != nil {
		return err
	}
	if actor.Role != role {
		return ErrForbidden
	}
	return nil
}
func newID(prefix string) string { return prefix + "_" + uuid.NewString() }
func (s *Service) record(ctx context.Context, actor Actor, action, entityType, entityID, details string) {
	if s.audit != nil {
		_ = s.audit.RecordResourceAction(ctx, actor, action, entityType, entityID, details)
	}
}
