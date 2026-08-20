package sqlite

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"skillflow/internal/domain"
)

type FailureRepo struct {
	db *DB
}

func NewFailureRepo(db *DB) *FailureRepo {
	return &FailureRepo{db: db}
}

func (r *FailureRepo) Insert(ctx context.Context, f *domain.PermanentFailure) error {
	_, err := r.db.conn.ExecContext(ctx, `
		INSERT INTO permanent_failures
			(id, entity_type, entity_id, last_error, attempts, failed_at, status, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		f.ID, f.EntityType, f.EntityID, f.LastError, f.Attempts,
		f.FailedAt.Format(time.RFC3339Nano), string(f.Status),
		f.CreatedAt.Format(time.RFC3339Nano), f.UpdatedAt.Format(time.RFC3339Nano),
	)
	if err != nil {
		return fmt.Errorf("failure insert: %w", err)
	}
	return nil
}

func (r *FailureRepo) GetByID(ctx context.Context, id string) (*domain.PermanentFailure, error) {
	row := r.db.conn.QueryRowContext(ctx, `
		SELECT id, entity_type, entity_id, last_error, attempts, failed_at, status, created_at, updated_at
		FROM permanent_failures WHERE id = ?`, id)
	f, err := scanFailure(row)
	if err != nil {
		return nil, fmt.Errorf("failure get by id: %w", err)
	}
	return f, nil
}

func (r *FailureRepo) List(ctx context.Context, status domain.FailureStatus, page, pageSize int) ([]domain.PermanentFailure, int, error) {
	if page < 1 {
		page = 1
	}
	if pageSize <= 0 || pageSize > 500 {
		pageSize = 50
	}
	offset := (page - 1) * pageSize
	var total int
	err := r.db.conn.QueryRowContext(ctx,
		"SELECT COUNT(*) FROM permanent_failures WHERE status = ? OR ? = ''",
		string(status), string(status),
	).Scan(&total)
	if err != nil {
		return nil, 0, fmt.Errorf("failure count: %w", err)
	}
	query := `
		SELECT id, entity_type, entity_id, last_error, attempts, failed_at, status, created_at, updated_at
		FROM permanent_failures`
	args := []any{}
	if status != "" {
		query += " WHERE status = ?"
		args = append(args, string(status))
	}
	query += " ORDER BY failed_at DESC LIMIT ? OFFSET ?"
	args = append(args, pageSize, offset)
	rows, err := r.db.conn.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, 0, fmt.Errorf("failure list: %w", err)
	}
	defer rows.Close()
	var failures []domain.PermanentFailure
	for rows.Next() {
		f, err := scanFailure(rows)
		if err != nil {
			return nil, 0, err
		}
		failures = append(failures, *f)
	}
	return failures, total, rows.Err()
}

func (r *FailureRepo) UpdateStatus(ctx context.Context, id string, status domain.FailureStatus, now time.Time) error {
	_, err := r.db.conn.ExecContext(ctx,
		"UPDATE permanent_failures SET status = ?, updated_at = ? WHERE id = ?",
		string(status), now.Format(time.RFC3339Nano), id)
	if err != nil {
		return fmt.Errorf("failure update status: %w", err)
	}
	return nil
}

func scanFailure(s rowScanner) (*domain.PermanentFailure, error) {
	var f domain.PermanentFailure
	var status string
	var failedAt, createdAt, updatedAt string
	err := s.Scan(
		&f.ID, &f.EntityType, &f.EntityID, &f.LastError, &f.Attempts,
		&failedAt, &status, &createdAt, &updatedAt,
	)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, fmt.Errorf("%w", domain.ErrPermanentFailure)
		}
		return nil, err
	}
	f.Status = domain.FailureStatus(status)
	f.FailedAt, _ = time.Parse(time.RFC3339Nano, failedAt)
	f.CreatedAt, _ = time.Parse(time.RFC3339Nano, createdAt)
	f.UpdatedAt, _ = time.Parse(time.RFC3339Nano, updatedAt)
	return &f, nil
}
