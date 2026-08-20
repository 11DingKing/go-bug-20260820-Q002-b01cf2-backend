package sqlite

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"skillflow/internal/domain"
)

type StepRepo struct {
	db *DB
}

func NewStepRepo(db *DB) *StepRepo {
	return &StepRepo{db: db}
}

func (r *StepRepo) Insert(ctx context.Context, d *domain.Step) error {
	_, err := r.db.conn.ExecContext(ctx, `
		INSERT INTO steps (id, cohort_id, doc_type, format, content_ref, checksum, status, parsed_at, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		d.ID, d.CohortID, string(d.Type), string(d.Format),
		d.ContentRef, d.Checksum, string(d.Status),
		nullableTime(d.ParsedAt), d.CreatedAt.Format(time.RFC3339Nano),
	)
	if err != nil {
		return fmt.Errorf("step insert: %w", err)
	}
	return nil
}

func (r *StepRepo) GetByID(ctx context.Context, id string) (*domain.Step, error) {
	row := r.db.conn.QueryRowContext(ctx, `
		SELECT id, cohort_id, doc_type, format, content_ref, checksum, status, parsed_at, created_at
		FROM steps WHERE id = ?`, id)
	d, err := scanStep(row)
	if err != nil {
		return nil, fmt.Errorf("step get by id: %w", err)
	}
	return d, nil
}

func (r *StepRepo) ListByCohort(ctx context.Context, cohortID string) ([]domain.Step, error) {
	rows, err := r.db.conn.QueryContext(ctx, `
		SELECT id, cohort_id, doc_type, format, content_ref, checksum, status, parsed_at, created_at
		FROM steps WHERE cohort_id = ? ORDER BY created_at ASC`, cohortID)
	if err != nil {
		return nil, fmt.Errorf("step list by cohort: %w", err)
	}
	defer rows.Close()
	var docs []domain.Step
	for rows.Next() {
		d, err := scanStep(rows)
		if err != nil {
			return nil, err
		}
		docs = append(docs, *d)
	}
	return docs, rows.Err()
}

func (r *StepRepo) UpdateStatus(ctx context.Context, id string, status domain.StepStatus, parsedAt *time.Time) error {
	_, err := r.db.conn.ExecContext(ctx,
		"UPDATE steps SET status = ?, parsed_at = ? WHERE id = ?",
		string(status), nullableTime(parsedAt), id)
	if err != nil {
		return fmt.Errorf("step update status: %w", err)
	}
	return nil
}

func nullableTime(t *time.Time) any {
	if t == nil {
		return nil
	}
	return t.Format(time.RFC3339Nano)
}

func scanStep(s rowScanner) (*domain.Step, error) {
	var d domain.Step
	var parsedAt sql.NullString
	var createdAt string
	var docType, format, status string
	err := s.Scan(
		&d.ID, &d.CohortID, &docType, &format,
		&d.ContentRef, &d.Checksum, &status, &parsedAt, &createdAt,
	)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, fmt.Errorf("%w", domain.ErrStepMalformed)
		}
		return nil, err
	}
	d.Type = domain.StepType(docType)
	d.Format = domain.StepFormat(format)
	d.Status = domain.StepStatus(status)
	d.CreatedAt, _ = time.Parse(time.RFC3339Nano, createdAt)
	if parsedAt.Valid {
		t, _ := time.Parse(time.RFC3339Nano, parsedAt.String)
		d.ParsedAt = &t
	}
	return &d, nil
}
