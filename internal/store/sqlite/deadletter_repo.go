package sqlite

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"skillflow/internal/deadletter"
	"skillflow/internal/domain"
)

// DeadLetterRepo implements deadletter.Repository against SQLite. It embeds
// FailureRepo for the failure CRUD operations and adds the dedup query and the
// transactional requeue that resets the source entity and advances the dead
// letter status in a single commit.
type DeadLetterRepo struct {
	*FailureRepo
	runner *TxRunner
}

// NewDeadLetterRepo builds a DeadLetterRepo bound to the given DB and
// transaction runner.
func NewDeadLetterRepo(db *DB, runner *TxRunner) *DeadLetterRepo {
	return &DeadLetterRepo{FailureRepo: NewFailureRepo(db), runner: runner}
}

// GetActiveByEntity returns the most recent non-terminal dead letter for the
// given entity, or an error wrapping domain.ErrPermanentFailure when none
// exists. This powers the Bury dedup check.
func (r *DeadLetterRepo) GetActiveByEntity(ctx context.Context, entityType, entityID string) (*domain.PermanentFailure, error) {
	row := r.db.conn.QueryRowContext(ctx, `
		SELECT id, entity_type, entity_id, last_error, attempts, failed_at, status, created_at, updated_at
		FROM permanent_failures
		WHERE entity_type = ? AND entity_id = ? AND status != ?
		ORDER BY updated_at DESC
		LIMIT 1`,
		entityType, entityID, string(domain.FailureStatusRetried))
	f, err := scanFailure(row)
	if err != nil {
		return nil, fmt.Errorf("deadletter get active: %w", err)
	}
	return f, nil
}

// Requeue transactionally resets the source entity (callback receipt or operation) to
// pending and marks the dead letter as manual_retry_pending. If any statement
// fails the whole transaction is rolled back, leaving no half-applied state.
func (r *DeadLetterRepo) Requeue(ctx context.Context, failureID string, entityType string, entityID string, now time.Time) error {
	nowStr := now.Format(time.RFC3339Nano)
	return r.runner.RunInTx(ctx, func(tx *sql.Tx) error {
		switch entityType {
		case "callback":
			res, err := tx.ExecContext(ctx, `
				UPDATE callback_receipts
				SET status = ?, next_retry_at = NULL, updated_at = ?
				WHERE id = ?`,
				string(domain.CallbackStatusPending), nowStr, entityID)
			if err != nil {
				return fmt.Errorf("reset callback receipt: %w", err)
			}
			if n, _ := res.RowsAffected(); n == 0 {
				return fmt.Errorf("%w: callback %s not found", domain.ErrPermanentFailure, entityID)
			}
		case "operation":
			res, err := tx.ExecContext(ctx, `
				UPDATE execution_operations
				SET status = ?, next_retry_at = NULL, updated_at = ?
				WHERE id = ?`,
				string(domain.OperationStatusPending), nowStr, entityID)
			if err != nil {
				return fmt.Errorf("reset execution operation: %w", err)
			}
			if n, _ := res.RowsAffected(); n == 0 {
				return fmt.Errorf("%w: operation %s not found", domain.ErrPermanentFailure, entityID)
			}
		default:
			return fmt.Errorf("deadletter requeue: unknown entity type %q", entityType)
		}
		res, err := tx.ExecContext(ctx, `
			UPDATE permanent_failures
			SET status = ?, updated_at = ?
			WHERE id = ? AND status != ?`,
			string(domain.FailureStatusManualRetryPending), nowStr, failureID,
			string(domain.FailureStatusRetried))
		if err != nil {
			return fmt.Errorf("mark dead letter manual retry: %w", err)
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return fmt.Errorf("%w: dead letter %s is terminal or missing", domain.ErrPermanentFailure, failureID)
		}
		return nil
	})
}

// Compile-time assertion that DeadLetterRepo satisfies the deadletter.Repository
// contract. The import is intentional (dependency inversion: the persistence
// layer implements the service-layer interface).
var _ deadletter.Repository = (*DeadLetterRepo)(nil)
