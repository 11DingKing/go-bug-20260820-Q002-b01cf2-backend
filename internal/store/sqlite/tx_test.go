package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"skillflow/internal/domain"
)

func TestTxRunnerCommitPersists(t *testing.T) {
	db := newTestDB(t)
	runner := NewTxRunner(db)
	ctx := context.Background()
	now := time.Now().UTC()
	cohort := makeCohort("bat_tx_commit", 1, now)
	repo := NewCohortRepo(db)
	require.NoError(t, repo.Insert(ctx, cohort))
	err := runner.RunInTx(ctx, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx,
			"UPDATE cohorts SET status = ? WHERE id = ?",
			string(domain.CohortStatusQueued), cohort.ID)
		return err
	})
	require.NoError(t, err)
	got, err := repo.GetByID(ctx, cohort.ID)
	require.NoError(t, err)
	assert.Equal(t, domain.CohortStatusQueued, got.Status)
}

func TestTxRunnerRollbackOnFunctionError(t *testing.T) {
	db := newTestDB(t)
	runner := NewTxRunner(db)
	ctx := context.Background()
	now := time.Now().UTC()
	cohort := makeCohort("bat_tx_rb", 1, now)
	repo := NewCohortRepo(db)
	require.NoError(t, repo.Insert(ctx, cohort))
	expectedErr := errors.New("intentional failure")
	err := runner.RunInTx(ctx, func(tx *sql.Tx) error {
		_, e := tx.ExecContext(ctx,
			"UPDATE cohorts SET status = ? WHERE id = ?",
			string(domain.CohortStatusQueued), cohort.ID)
		if e != nil {
			return e
		}
		return expectedErr
	})
	assert.ErrorIs(t, err, expectedErr)
	got, err := repo.GetByID(ctx, cohort.ID)
	require.NoError(t, err)
	assert.Equal(t, domain.CohortStatusReceived, got.Status)
}

func TestTxRunnerRollbackOnPanic(t *testing.T) {
	db := newTestDB(t)
	runner := NewTxRunner(db)
	ctx := context.Background()
	now := time.Now().UTC()
	cohort := makeCohort("bat_tx_panic", 1, now)
	repo := NewCohortRepo(db)
	require.NoError(t, repo.Insert(ctx, cohort))
	assert.Panics(t, func() {
		_ = runner.RunInTx(ctx, func(tx *sql.Tx) error {
			_, _ = tx.ExecContext(ctx,
				"UPDATE cohorts SET status = ? WHERE id = ?",
				string(domain.CohortStatusQueued), cohort.ID)
			panic("boom")
		})
	})
	got, err := repo.GetByID(ctx, cohort.ID)
	require.NoError(t, err)
	assert.Equal(t, domain.CohortStatusReceived, got.Status)
}

func TestTxRunnerCommitWithMultipleOperations(t *testing.T) {
	db := newTestDB(t)
	runner := NewTxRunner(db)
	ctx := context.Background()
	now := time.Now().UTC()
	cohortRepo := NewCohortRepo(db)
	operationRepo := NewOperationRepo(db)
	cohort := makeCohort("bat_multi", 1, now)
	require.NoError(t, cohortRepo.Insert(ctx, cohort))
	err := runner.RunInTx(ctx, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, "UPDATE cohorts SET status = ? WHERE id = ?",
			string(domain.CohortStatusQueued), cohort.ID)
		if err != nil {
			return err
		}
		operation := makeOperation("tsk_multi", cohort.ID, now)
		_, err = tx.ExecContext(ctx,
			`INSERT INTO execution_operations (id, cohort_id, assignee, lease_expiry, status, claimed_at, completed_at, result, attempt_count, error, created_at, updated_at)
			 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			operation.ID, operation.CohortID, nil, nil,
			string(operation.Status), nil, nil, "", 0, "",
			operation.CreatedAt.Format(time.RFC3339Nano), operation.UpdatedAt.Format(time.RFC3339Nano))
		return err
	})
	require.NoError(t, err)
	bGot, _ := cohortRepo.GetByID(ctx, cohort.ID)
	assert.Equal(t, domain.CohortStatusQueued, bGot.Status)
	tGot, err := operationRepo.GetByID(ctx, "tsk_multi")
	require.NoError(t, err)
	assert.Equal(t, "bat_multi", tGot.CohortID)
}

func TestTxRunnerRollbackLeavesNoHalfRecord(t *testing.T) {
	db := newTestDB(t)
	runner := NewTxRunner(db)
	ctx := context.Background()
	now := time.Now().UTC()
	cohortRepo := NewCohortRepo(db)
	cohort := makeCohort("bat_half", 1, now)
	require.NoError(t, cohortRepo.Insert(ctx, cohort))
	err := runner.RunInTx(ctx, func(tx *sql.Tx) error {
		_, e := tx.ExecContext(ctx,
			"UPDATE cohorts SET status = ? WHERE id = ?",
			string(domain.CohortStatusQueued), cohort.ID)
		if e != nil {
			return e
		}
		return errors.New("rollback after partial work")
	})
	require.Error(t, err)
	got, _ := cohortRepo.GetByID(ctx, cohort.ID)
	assert.Equal(t, domain.CohortStatusReceived, got.Status)
}
