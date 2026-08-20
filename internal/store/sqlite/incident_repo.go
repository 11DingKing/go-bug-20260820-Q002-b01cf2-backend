package sqlite

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"skillflow/internal/domain"
)

type IncidentRepo struct {
	db *DB
}

func NewIncidentRepo(db *DB) *IncidentRepo {
	return &IncidentRepo{db: db}
}

func (r *IncidentRepo) Insert(ctx context.Context, q *domain.IsolatedPart) error {
	_, err := r.db.conn.ExecContext(ctx, `
		INSERT INTO isolated_parts
			(id, cohort_id, step_id, reason, detail, status, original_record_ref,
			 notified_at, retry_count, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		q.ID, q.CohortID, nullableString(q.StepID),
		string(q.Reason), q.Detail, string(q.Status),
		nullableString(q.OriginalRecordRef), nullableTime(q.NotifiedAt),
		q.RetryCount, q.CreatedAt.Format(time.RFC3339Nano), q.UpdatedAt.Format(time.RFC3339Nano),
	)
	if err != nil {
		return fmt.Errorf("incident insert: %w", err)
	}
	return nil
}

func (r *IncidentRepo) GetByID(ctx context.Context, id string) (*domain.IsolatedPart, error) {
	row := r.db.conn.QueryRowContext(ctx, `
		SELECT id, cohort_id, step_id, reason, detail, status, original_record_ref,
		       notified_at, retry_count, created_at, updated_at
		FROM isolated_parts WHERE id = ?`, id)
	q, err := scanIncident(row)
	if err != nil {
		return nil, fmt.Errorf("incident get by id: %w", err)
	}
	return q, nil
}

func (r *IncidentRepo) List(ctx context.Context, status domain.IncidentStatus, page, pageSize int) ([]domain.IsolatedPart, int, error) {
	if page < 1 {
		page = 1
	}
	if pageSize <= 0 || pageSize > 500 {
		pageSize = 50
	}
	offset := (page - 1) * pageSize
	var total int
	err := r.db.conn.QueryRowContext(ctx,
		"SELECT COUNT(*) FROM isolated_parts WHERE status = ? OR ? = ''",
		string(status), string(status),
	).Scan(&total)
	if err != nil {
		return nil, 0, fmt.Errorf("incident count: %w", err)
	}
	query := `
		SELECT id, cohort_id, step_id, reason, detail, status, original_record_ref,
		       notified_at, retry_count, created_at, updated_at
		FROM isolated_parts`
	args := []any{}
	if status != "" {
		query += " WHERE status = ?"
		args = append(args, string(status))
	}
	query += " ORDER BY created_at DESC LIMIT ? OFFSET ?"
	args = append(args, pageSize, offset)
	rows, err := r.db.conn.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, 0, fmt.Errorf("incident list: %w", err)
	}
	defer rows.Close()
	var parts []domain.IsolatedPart
	for rows.Next() {
		q, err := scanIncident(rows)
		if err != nil {
			return nil, 0, err
		}
		parts = append(parts, *q)
	}
	return parts, total, rows.Err()
}

func (r *IncidentRepo) Update(ctx context.Context, q *domain.IsolatedPart) error {
	_, err := r.db.conn.ExecContext(ctx, `
		UPDATE isolated_parts
		SET step_id = ?, reason = ?, detail = ?, status = ?, original_record_ref = ?,
		    notified_at = ?, retry_count = ?, updated_at = ?
		WHERE id = ?`,
		nullableString(q.StepID), string(q.Reason), q.Detail, string(q.Status),
		nullableString(q.OriginalRecordRef), nullableTime(q.NotifiedAt),
		q.RetryCount, q.UpdatedAt.Format(time.RFC3339Nano), q.ID)
	if err != nil {
		return fmt.Errorf("incident update: %w", err)
	}
	return nil
}

func (r *IncidentRepo) ListByCohort(ctx context.Context, cohortID string) ([]domain.IsolatedPart, error) {
	rows, err := r.db.conn.QueryContext(ctx, `
		SELECT id, cohort_id, step_id, reason, detail, status, original_record_ref,
		       notified_at, retry_count, created_at, updated_at
		FROM isolated_parts WHERE cohort_id = ? ORDER BY created_at ASC`, cohortID)
	if err != nil {
		return nil, fmt.Errorf("incident list by cohort: %w", err)
	}
	defer rows.Close()
	var parts []domain.IsolatedPart
	for rows.Next() {
		q, err := scanIncident(rows)
		if err != nil {
			return nil, err
		}
		parts = append(parts, *q)
	}
	return parts, rows.Err()
}

func scanIncident(s rowScanner) (*domain.IsolatedPart, error) {
	var q domain.IsolatedPart
	var docID, origRef sql.NullString
	var notifiedAt sql.NullString
	var reason, status string
	var createdAt, updatedAt string
	err := s.Scan(
		&q.ID, &q.CohortID, &docID, &reason, &q.Detail, &status,
		&origRef, &notifiedAt, &q.RetryCount, &createdAt, &updatedAt,
	)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, fmt.Errorf("%w", domain.ErrIncidentActive)
		}
		return nil, err
	}
	q.StepID = docID.String
	q.OriginalRecordRef = origRef.String
	q.Reason = domain.IncidentReason(reason)
	q.Status = domain.IncidentStatus(status)
	q.NotifiedAt = parseTimePtr(notifiedAt)
	q.CreatedAt, _ = time.Parse(time.RFC3339Nano, createdAt)
	q.UpdatedAt, _ = time.Parse(time.RFC3339Nano, updatedAt)
	return &q, nil
}
