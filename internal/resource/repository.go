package resource

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

type Repository struct {
	db *sql.DB
}

func NewRepository(db *sql.DB) *Repository { return &Repository{db: db} }

func (r *Repository) CreateUnit(ctx context.Context, unit *ResourceUnit) error {
	_, err := r.db.ExecContext(ctx, `INSERT INTO resource_units
		(id,name,facility_code,capability_tags,capacity,supervisor_capacity,state,state_reason,version,created_at,updated_at)
		VALUES(?,?,?,?,?,?,?,?,?,?,?)`, unit.ID, unit.Name, unit.FacilityCode, unit.CapabilityTags,
		unit.Capacity, unit.SupervisorCapacity, unit.State, unit.StateReason, unit.Version,
		formatTime(unit.CreatedAt), formatTime(unit.UpdatedAt))
	if err != nil {
		return fmt.Errorf("create resource unit: %w", err)
	}
	return nil
}

func (r *Repository) UpdateUnitState(ctx context.Context, id string, expectedVersion int, state UnitState, reason string, now time.Time) error {
	result, err := r.db.ExecContext(ctx, `UPDATE resource_units SET state=?,state_reason=?,version=version+1,updated_at=?
		WHERE id=? AND version=?`, state, reason, formatTime(now), id, expectedVersion)
	if err != nil {
		return fmt.Errorf("update resource state: %w", err)
	}
	count, _ := result.RowsAffected()
	if count == 0 {
		return ErrConflict
	}
	return nil
}

func (r *Repository) CreateWindow(ctx context.Context, window *ResourceWindow) error {
	_, err := r.db.ExecContext(ctx, `INSERT INTO resource_windows
		(id,resource_id,starts_at,ends_at,capacity,required_supervisors,state,version,created_by,created_at,updated_at)
		VALUES(?,?,?,?,?,?,?,?,?,?,?)`, window.ID, window.ResourceID, formatTime(window.StartsAt), formatTime(window.EndsAt),
		window.Capacity, window.RequiredSupervisors, window.State, window.Version, window.CreatedBy,
		formatTime(window.CreatedAt), formatTime(window.UpdatedAt))
	if err != nil {
		return fmt.Errorf("create resource window: %w", err)
	}
	return nil
}

func (r *Repository) GetWindow(ctx context.Context, id string) (*ResourceWindow, error) {
	row := r.db.QueryRowContext(ctx, `SELECT id,resource_id,starts_at,ends_at,capacity,required_supervisors,
		state,version,created_by,created_at,updated_at FROM resource_windows WHERE id=?`, id)
	var w ResourceWindow
	var starts, ends, created, updated string
	if err := row.Scan(&w.ID, &w.ResourceID, &starts, &ends, &w.Capacity, &w.RequiredSupervisors, &w.State, &w.Version,
		&w.CreatedBy, &created, &updated); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, fmt.Errorf("get resource window: %w", err)
	}
	w.StartsAt = parseTime(starts)
	w.EndsAt = parseTime(ends)
	w.CreatedAt = parseTime(created)
	w.UpdatedAt = parseTime(updated)
	return &w, nil
}

func (r *Repository) ListWindows(ctx context.Context, resourceID string, state WindowState, page, pageSize int) ([]ResourceWindow, int, error) {
	if page < 1 {
		page = 1
	}
	if pageSize < 1 || pageSize > 200 {
		pageSize = 50
	}
	where := "WHERE (?='' OR resource_id=?) AND (?='' OR state=?)"
	args := []any{resourceID, resourceID, state, state}
	var total int
	if err := r.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM resource_windows "+where, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	rows, err := r.db.QueryContext(ctx, `SELECT id,resource_id,starts_at,ends_at,capacity,required_supervisors,
		state,version,created_by,created_at,updated_at FROM resource_windows `+where+` ORDER BY starts_at,id LIMIT ? OFFSET ?`,
		append(args, pageSize, (page-1)*pageSize)...)
	if err != nil {
		return nil, 0, fmt.Errorf("list resource windows: %w", err)
	}
	defer rows.Close()
	items := make([]ResourceWindow, 0)
	for rows.Next() {
		var w ResourceWindow
		var starts, ends, created, updated string
		if err := rows.Scan(&w.ID, &w.ResourceID, &starts, &ends, &w.Capacity, &w.RequiredSupervisors, &w.State, &w.Version,
			&w.CreatedBy, &created, &updated); err != nil {
			return nil, 0, err
		}
		w.StartsAt = parseTime(starts)
		w.EndsAt = parseTime(ends)
		w.CreatedAt = parseTime(created)
		w.UpdatedAt = parseTime(updated)
		items = append(items, w)
	}
	return items, total, rows.Err()
}

func (r *Repository) LockWindow(ctx context.Context, reservation *Reservation, expectedVersion int) error {
	tx, err := r.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return fmt.Errorf("begin resource lock: %w", err)
	}
	defer tx.Rollback()
	var state WindowState
	var capacity, supervisors int
	var resourceID string
	err = tx.QueryRowContext(ctx, `SELECT resource_id,state,capacity,required_supervisors FROM resource_windows WHERE id=?`, reservation.WindowID).
		Scan(&resourceID, &state, &capacity, &supervisors)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	if state != WindowOpen || resourceID != reservation.ResourceID || reservation.Participants > capacity || reservation.Supervisors < supervisors {
		return ErrConflict
	}
	result, err := tx.ExecContext(ctx, `UPDATE resource_windows SET state='locked',version=version+1,updated_at=?
		WHERE id=? AND state='open' AND version=?`, formatTime(reservation.UpdatedAt), reservation.WindowID, expectedVersion)
	if err != nil {
		return err
	}
	changed, _ := result.RowsAffected()
	if changed != 1 {
		return ErrConflict
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO resource_reservations
		(id,window_id,resource_id,cohort_id,plan_version,priority,participants,supervisors,state,lease_owner,lease_expires_at,cancel_reason,created_at,updated_at)
		VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?)`, reservation.ID, reservation.WindowID, reservation.ResourceID, reservation.CohortID,
		reservation.PlanVersion, reservation.Priority, reservation.Participants, reservation.Supervisors, reservation.State,
		reservation.LeaseOwner, formatTime(reservation.LeaseExpiresAt), reservation.CancelReason,
		formatTime(reservation.CreatedAt), formatTime(reservation.UpdatedAt))
	if err != nil {
		return fmt.Errorf("insert reservation: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit resource lock: %w", err)
	}
	return nil
}

func (r *Repository) CancelReservation(ctx context.Context, id, reason string, now time.Time) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var windowID string
	var state ReservationState
	if err := tx.QueryRowContext(ctx, `SELECT window_id,state FROM resource_reservations WHERE id=?`, id).Scan(&windowID, &state); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		}
		return err
	}
	if state != ReservationLocked && state != ReservationExecuting {
		return ErrInvalidTransition
	}
	if _, err = tx.ExecContext(ctx, `UPDATE resource_reservations SET state='cancelled',cancel_reason=?,updated_at=? WHERE id=?`, reason, formatTime(now), id); err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, `UPDATE resource_windows SET state='open',version=version+1,updated_at=? WHERE id=?`, formatTime(now), windowID); err != nil {
		return err
	}
	return tx.Commit()
}

func (r *Repository) CreateCompensation(ctx context.Context, action *CompensationAction) error {
	_, err := r.db.ExecContext(ctx, `INSERT INTO compensation_actions
		(id,cohort_id,reservation_id,reason,resume_from_step,state,attempt_count,next_attempt_at,last_error,created_by,created_at,updated_at)
		VALUES(?,?,?,?,?,?,?,?,?,?,?,?)`, action.ID, action.CohortID, action.ReservationID, action.Reason, action.ResumeFromStep,
		action.State, action.AttemptCount, nullableTime(action.NextAttemptAt), action.LastError, action.CreatedBy, formatTime(action.CreatedAt), formatTime(action.UpdatedAt))
	if err != nil {
		return fmt.Errorf("create compensation: %w", err)
	}
	return nil
}

func (r *Repository) SaveAssessment(ctx context.Context, assessment *AssessmentRecord) error {
	_, err := r.db.ExecContext(ctx, `INSERT INTO assessment_records
		(id,cohort_id,reservation_id,assessor_id,qualification,witnessed,passed,evidence_digest,submitted_at)
		VALUES(?,?,?,?,?,?,?,?,?)`, assessment.ID, assessment.CohortID, assessment.ReservationID, assessment.AssessorID,
		assessment.Qualification, boolInt(assessment.Witnessed), boolInt(assessment.Passed), assessment.EvidenceDigest, formatTime(assessment.SubmittedAt))
	if err != nil {
		return fmt.Errorf("save assessment: %w", err)
	}
	return nil
}

func (r *Repository) IssueRelease(ctx context.Context, decision *ReleaseDecision) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var passed, witnessed int
	if err := tx.QueryRowContext(ctx, `SELECT passed,witnessed FROM assessment_records WHERE id=? AND cohort_id=?`, decision.AssessmentID, decision.CohortID).Scan(&passed, &witnessed); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return ErrUnsafeRelease
		}
		return err
	}
	if decision.State == ReleaseGranted && (passed != 1 || witnessed != 1) {
		return ErrUnsafeRelease
	}
	var openIncidents int
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM isolated_parts WHERE cohort_id=? AND status NOT IN ('recovered','resolved')`, decision.CohortID).Scan(&openIncidents); err != nil {
		return err
	}
	if decision.State == ReleaseGranted && openIncidents > 0 {
		return ErrUnsafeRelease
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO release_decisions(id,cohort_id,coordinator_id,state,reason,assessment_id,plan_version,decided_at)
		VALUES(?,?,?,?,?,?,?,?)`, decision.ID, decision.CohortID, decision.CoordinatorID, decision.State, decision.Reason,
		decision.AssessmentID, decision.PlanVersion, formatTime(decision.DecidedAt))
	if err != nil {
		return fmt.Errorf("issue release: %w", err)
	}
	return tx.Commit()
}

func formatTime(t time.Time) string { return t.UTC().Format(time.RFC3339Nano) }
func parseTime(v string) time.Time  { t, _ := time.Parse(time.RFC3339Nano, v); return t }
func nullableTime(t *time.Time) any {
	if t == nil {
		return nil
	}
	return formatTime(*t)
}
func boolInt(v bool) int {
	if v {
		return 1
	}
	return 0
}
