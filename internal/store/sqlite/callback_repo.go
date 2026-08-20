package sqlite

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"skillflow/internal/domain"
)

type CallbackRepo struct {
	db *DB
}

func NewCallbackRepo(db *DB) *CallbackRepo {
	return &CallbackRepo{db: db}
}

func (r *CallbackRepo) Insert(ctx context.Context, c *domain.CallbackReceipt) error {
	_, err := r.db.conn.ExecContext(ctx, `
		INSERT INTO callback_receipts
			(id, cohort_id, target_type, target_addr, status, attempts,
			 next_retry_at, last_error, signature, payload, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		c.ID, c.CohortID, string(c.TargetType), c.TargetAddr,
		string(c.Status), c.Attempts, nullableTime(c.NextRetryAt),
		nullableString(c.LastError), c.Signature, c.Payload,
		c.CreatedAt.Format(time.RFC3339Nano), c.UpdatedAt.Format(time.RFC3339Nano),
	)
	if err != nil {
		return fmt.Errorf("callback insert: %w", err)
	}
	return nil
}

func (r *CallbackRepo) GetByID(ctx context.Context, id string) (*domain.CallbackReceipt, error) {
	row := r.db.conn.QueryRowContext(ctx, `
		SELECT id, cohort_id, target_type, target_addr, status, attempts,
		       next_retry_at, last_error, signature, payload, created_at, updated_at
		FROM callback_receipts WHERE id = ?`, id)
	c, err := scanCallback(row)
	if err != nil {
		return nil, fmt.Errorf("callback get by id: %w", err)
	}
	return c, nil
}

func (r *CallbackRepo) ListPendingRetry(ctx context.Context, now time.Time) ([]domain.CallbackReceipt, error) {
	rows, err := r.db.conn.QueryContext(ctx, `
		SELECT id, cohort_id, target_type, target_addr, status, attempts,
		       next_retry_at, last_error, signature, payload, created_at, updated_at
		FROM callback_receipts
		WHERE status IN ('pending', 'failed') AND (next_retry_at IS NULL OR next_retry_at <= ?)
		ORDER BY next_retry_at ASC`, now.Format(time.RFC3339Nano))
	if err != nil {
		return nil, fmt.Errorf("callback list pending retry: %w", err)
	}
	defer rows.Close()
	var receipts []domain.CallbackReceipt
	for rows.Next() {
		c, err := scanCallback(rows)
		if err != nil {
			return nil, err
		}
		receipts = append(receipts, *c)
	}
	return receipts, rows.Err()
}

func (r *CallbackRepo) Update(ctx context.Context, c *domain.CallbackReceipt) error {
	_, err := r.db.conn.ExecContext(ctx, `
		UPDATE callback_receipts
		SET status = ?, attempts = ?, next_retry_at = ?, last_error = ?, updated_at = ?
		WHERE id = ?`,
		string(c.Status), c.Attempts, nullableTime(c.NextRetryAt),
		nullableString(c.LastError), c.UpdatedAt.Format(time.RFC3339Nano), c.ID)
	if err != nil {
		return fmt.Errorf("callback update: %w", err)
	}
	return nil
}

func (r *CallbackRepo) List(ctx context.Context, status domain.CallbackStatus, page, pageSize int) ([]domain.CallbackReceipt, int, error) {
	if page < 1 {
		page = 1
	}
	if pageSize <= 0 || pageSize > 500 {
		pageSize = 50
	}
	offset := (page - 1) * pageSize
	var total int
	err := r.db.conn.QueryRowContext(ctx,
		"SELECT COUNT(*) FROM callback_receipts WHERE status = ? OR ? = ''",
		string(status), string(status),
	).Scan(&total)
	if err != nil {
		return nil, 0, fmt.Errorf("callback count: %w", err)
	}
	query := `
		SELECT id, cohort_id, target_type, target_addr, status, attempts,
		       next_retry_at, last_error, signature, payload, created_at, updated_at
		FROM callback_receipts`
	args := []any{}
	if status != "" {
		query += " WHERE status = ?"
		args = append(args, string(status))
	}
	query += " ORDER BY created_at DESC LIMIT ? OFFSET ?"
	args = append(args, pageSize, offset)
	rows, err := r.db.conn.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, 0, fmt.Errorf("callback list: %w", err)
	}
	defer rows.Close()
	var receipts []domain.CallbackReceipt
	for rows.Next() {
		c, err := scanCallback(rows)
		if err != nil {
			return nil, 0, err
		}
		receipts = append(receipts, *c)
	}
	return receipts, total, rows.Err()
}

func (r *CallbackRepo) ExistsForCohort(ctx context.Context, cohortID string, targetType domain.CallbackTargetType) (bool, error) {
	var exists bool
	err := r.db.conn.QueryRowContext(ctx,
		"SELECT EXISTS(SELECT 1 FROM callback_receipts WHERE cohort_id = ? AND target_type = ? )",
		cohortID, string(targetType),
	).Scan(&exists)
	if err != nil {
		return false, fmt.Errorf("callback exists: %w", err)
	}
	return exists, nil
}

func scanCallback(s rowScanner) (*domain.CallbackReceipt, error) {
	var c domain.CallbackReceipt
	var nextRetry, lastErr sql.NullString
	var targetType, status string
	var createdAt, updatedAt string
	err := s.Scan(
		&c.ID, &c.CohortID, &targetType, &c.TargetAddr, &status,
		&c.Attempts, &nextRetry, &lastErr, &c.Signature, &c.Payload,
		&createdAt, &updatedAt,
	)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, fmt.Errorf("%w", domain.ErrDuplicateCallback)
		}
		return nil, err
	}
	c.TargetType = domain.CallbackTargetType(targetType)
	c.Status = domain.CallbackStatus(status)
	c.NextRetryAt = parseTimePtr(nextRetry)
	c.LastError = lastErr.String
	c.CreatedAt, _ = time.Parse(time.RFC3339Nano, createdAt)
	c.UpdatedAt, _ = time.Parse(time.RFC3339Nano, updatedAt)
	return &c, nil
}
