package sqlite

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"skillflow/internal/domain"
)

type OperationRepo struct {
	db *DB
}

func NewOperationRepo(db *DB) *OperationRepo {
	return &OperationRepo{db: db}
}

func (r *OperationRepo) Insert(ctx context.Context, t *domain.ExecutionOperation) error {
	_, err := r.db.conn.ExecContext(ctx, `
		INSERT INTO execution_operations
			(id, cohort_id, assignee, lease_expiry, next_retry_at, status, claimed_at, completed_at,
			 result, attempt_count, error, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		t.ID, t.CohortID, nullableString(t.Assignee), nullableTime(t.LeaseExpiry),
		nullableTime(t.NextRetryAt),
		string(t.Status), nullableTime(t.ClaimedAt), nullableTime(t.CompletedAt),
		t.Result, t.AttemptCount, nullableString(t.Error),
		t.CreatedAt.Format(time.RFC3339Nano), t.UpdatedAt.Format(time.RFC3339Nano),
	)
	if err != nil {
		return fmt.Errorf("operation insert: %w", err)
	}
	return nil
}

func (r *OperationRepo) GetByID(ctx context.Context, id string) (*domain.ExecutionOperation, error) {
	row := r.db.conn.QueryRowContext(ctx, operationSelectByID, id)
	t, err := scanOperation(row)
	if err != nil {
		return nil, fmt.Errorf("operation get by id: %w", err)
	}
	return t, nil
}

func (r *OperationRepo) ClaimNext(ctx context.Context, assignee string, leaseDuration time.Duration, now time.Time) (*domain.ExecutionOperation, error) {
	tx, err := r.db.conn.BeginTx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("begin tx for claim: %w", err)
	}
	defer tx.Rollback()
	var id string
	err = tx.QueryRowContext(ctx, `
		SELECT id FROM execution_operations
		WHERE status = 'pending' AND (next_retry_at IS NULL OR next_retry_at <= ?)
		ORDER BY created_at ASC
		LIMIT 1`, now.Format(time.RFC3339Nano)).Scan(&id)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, nil
		}
		return nil, fmt.Errorf("find pending operation: %w", err)
	}
	expiry := now.Add(leaseDuration)
	_, err = tx.ExecContext(ctx, `
		UPDATE execution_operations
		SET status = 'claimed', assignee = ?, lease_expiry = ?,
		    claimed_at = ?, attempt_count = attempt_count + 1, updated_at = ?
		WHERE id = ? AND status = 'pending'`,
		assignee, expiry.Format(time.RFC3339Nano),
		now.Format(time.RFC3339Nano), now.Format(time.RFC3339Nano), id)
	if err != nil {
		return nil, fmt.Errorf("claim operation: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("commit claim: %w", err)
	}
	return r.GetByID(ctx, id)
}

func (r *OperationRepo) Update(ctx context.Context, t *domain.ExecutionOperation) error {
	_, err := r.db.conn.ExecContext(ctx, `
		UPDATE execution_operations
		SET assignee = ?, lease_expiry = ?, next_retry_at = ?, status = ?, claimed_at = ?, completed_at = ?,
		    result = ?, attempt_count = ?, error = ?, updated_at = ?
		WHERE id = ?`,
		nullableString(t.Assignee), nullableTime(t.LeaseExpiry), nullableTime(t.NextRetryAt),
		string(t.Status), nullableTime(t.ClaimedAt), nullableTime(t.CompletedAt),
		t.Result, t.AttemptCount, nullableString(t.Error),
		t.UpdatedAt.Format(time.RFC3339Nano), t.ID)
	if err != nil {
		return fmt.Errorf("operation update: %w", err)
	}
	return nil
}

func (r *OperationRepo) ListExpired(ctx context.Context, now time.Time) ([]domain.ExecutionOperation, error) {
	rows, err := r.db.conn.QueryContext(ctx, `
		SELECT id, cohort_id, assignee, lease_expiry, next_retry_at, status, claimed_at, completed_at,
		       result, attempt_count, error, created_at, updated_at
		FROM execution_operations
		WHERE status = 'claimed' AND lease_expiry < ?`, now.Format(time.RFC3339Nano))
	if err != nil {
		return nil, fmt.Errorf("operation list expired: %w", err)
	}
	defer rows.Close()
	var operations []domain.ExecutionOperation
	for rows.Next() {
		t, err := scanOperation(rows)
		if err != nil {
			return nil, err
		}
		operations = append(operations, *t)
	}
	return operations, rows.Err()
}

func (r *OperationRepo) ListByStatus(ctx context.Context, status domain.OperationStatus, page, pageSize int) ([]domain.ExecutionOperation, int, error) {
	if page < 1 {
		page = 1
	}
	if pageSize <= 0 || pageSize > 500 {
		pageSize = 50
	}
	offset := (page - 1) * pageSize
	var total int
	err := r.db.conn.QueryRowContext(ctx,
		"SELECT COUNT(*) FROM execution_operations WHERE status = ? OR ? = ''",
		string(status), string(status),
	).Scan(&total)
	if err != nil {
		return nil, 0, fmt.Errorf("operation count: %w", err)
	}
	query := `
		SELECT id, cohort_id, assignee, lease_expiry, next_retry_at, status, claimed_at, completed_at,
		       result, attempt_count, error, created_at, updated_at
		FROM execution_operations`
	args := []any{}
	if status != "" {
		query += " WHERE status = ?"
		args = append(args, string(status))
	}
	query += " ORDER BY created_at ASC LIMIT ? OFFSET ?"
	args = append(args, pageSize, offset)
	rows, err := r.db.conn.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, 0, fmt.Errorf("operation list: %w", err)
	}
	defer rows.Close()
	var operations []domain.ExecutionOperation
	for rows.Next() {
		t, err := scanOperation(rows)
		if err != nil {
			return nil, 0, err
		}
		operations = append(operations, *t)
	}
	return operations, total, rows.Err()
}

func (r *OperationRepo) ListByCohort(ctx context.Context, cohortID string) ([]domain.ExecutionOperation, error) {
	rows, err := r.db.conn.QueryContext(ctx, `
		SELECT id, cohort_id, assignee, lease_expiry, next_retry_at, status, claimed_at, completed_at,
		       result, attempt_count, error, created_at, updated_at
		FROM execution_operations WHERE cohort_id = ? ORDER BY created_at ASC`, cohortID)
	if err != nil {
		return nil, fmt.Errorf("operation list by cohort: %w", err)
	}
	defer rows.Close()
	var operations []domain.ExecutionOperation
	for rows.Next() {
		t, err := scanOperation(rows)
		if err != nil {
			return nil, err
		}
		operations = append(operations, *t)
	}
	return operations, rows.Err()
}

func (r *OperationRepo) CountByStatus(ctx context.Context, status domain.OperationStatus) (int, error) {
	var count int
	err := r.db.conn.QueryRowContext(ctx,
		"SELECT COUNT(*) FROM execution_operations WHERE status = ?", string(status),
	).Scan(&count)
	if err != nil {
		return 0, fmt.Errorf("operation count by status: %w", err)
	}
	return count, nil
}

const operationSelectByID = `
	SELECT id, cohort_id, assignee, lease_expiry, next_retry_at, status, claimed_at, completed_at,
	       result, attempt_count, error, created_at, updated_at
	FROM execution_operations WHERE id = ?`

func scanOperation(s rowScanner) (*domain.ExecutionOperation, error) {
	var t domain.ExecutionOperation
	var assignee, errMsg sql.NullString
	var leaseExpiry, nextRetry, claimedAt, completedAt sql.NullString
	var createdAt, updatedAt string
	var status string
	err := s.Scan(
		&t.ID, &t.CohortID, &assignee, &leaseExpiry, &nextRetry, &status,
		&claimedAt, &completedAt, &t.Result, &t.AttemptCount, &errMsg,
		&createdAt, &updatedAt,
	)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, fmt.Errorf("%w", domain.ErrOperationNotFound)
		}
		return nil, err
	}
	t.Status = domain.OperationStatus(status)
	t.Assignee = assignee.String
	t.Error = errMsg.String
	t.LeaseExpiry = parseTimePtr(leaseExpiry)
	t.NextRetryAt = parseTimePtr(nextRetry)
	t.ClaimedAt = parseTimePtr(claimedAt)
	t.CompletedAt = parseTimePtr(completedAt)
	t.CreatedAt, _ = time.Parse(time.RFC3339Nano, createdAt)
	t.UpdatedAt, _ = time.Parse(time.RFC3339Nano, updatedAt)
	return &t, nil
}

func parseTimePtr(ns sql.NullString) *time.Time {
	if !ns.Valid || ns.String == "" {
		return nil
	}
	t, err := time.Parse(time.RFC3339Nano, ns.String)
	if err != nil {
		return nil
	}
	return &t
}
