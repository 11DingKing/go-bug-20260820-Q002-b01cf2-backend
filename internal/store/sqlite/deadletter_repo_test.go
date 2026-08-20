package sqlite

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"skillflow/internal/domain"
)

func newDeadLetterTestDB(t *testing.T) (*DB, *DeadLetterRepo) {
	t.Helper()
	db := newTestDB(t)
	runner := NewTxRunner(db)
	return db, NewDeadLetterRepo(db, runner)
}

func TestDeadLetterRepoInsertAndGetByID(t *testing.T) {
	_, repo := newDeadLetterTestDB(t)
	ctx := context.Background()
	now := time.Now().UTC()
	f := domain.NewPermanentFailure("flr_1", "callback", "cbk_1", "timeout", 5, now)
	require.NoError(t, repo.Insert(ctx, f))
	got, err := repo.GetByID(ctx, "flr_1")
	require.NoError(t, err)
	assert.Equal(t, "cbk_1", got.EntityID)
	assert.Equal(t, 5, got.Attempts)
	assert.Equal(t, domain.FailureStatusDeadLetter, got.Status)
}

func TestDeadLetterRepoGetActiveByEntityDedup(t *testing.T) {
	_, repo := newDeadLetterTestDB(t)
	ctx := context.Background()
	now := time.Now().UTC()
	f := domain.NewPermanentFailure("flr_2", "operation", "tsk_1", "exhausted", 3, now)
	require.NoError(t, repo.Insert(ctx, f))
	active, err := repo.GetActiveByEntity(ctx, "operation", "tsk_1")
	require.NoError(t, err)
	assert.Equal(t, "flr_2", active.ID)
	assert.Equal(t, domain.FailureStatusDeadLetter, active.Status)
}

func TestDeadLetterRepoGetActiveByEntitySkipsRetried(t *testing.T) {
	_, repo := newDeadLetterTestDB(t)
	ctx := context.Background()
	now := time.Now().UTC()
	f := domain.NewPermanentFailure("flr_3", "operation", "tsk_2", "exhausted", 3, now)
	f.MarkRetried(now.Add(time.Minute))
	require.NoError(t, repo.Insert(ctx, f))
	_, err := repo.GetActiveByEntity(ctx, "operation", "tsk_2")
	require.Error(t, err)
	assert.ErrorIs(t, err, domain.ErrPermanentFailure)
}

func TestDeadLetterRepoGetActiveByEntityMissing(t *testing.T) {
	_, repo := newDeadLetterTestDB(t)
	_, err := repo.GetActiveByEntity(context.Background(), "callback", "nope")
	require.Error(t, err)
	assert.ErrorIs(t, err, domain.ErrPermanentFailure)
}

func TestDeadLetterRepoRequeueResetsCallback(t *testing.T) {
	db, repo := newDeadLetterTestDB(t)
	ctx := context.Background()
	now := time.Now().UTC()
	cbRepo := NewCallbackRepo(db)
	cohortRepo := NewCohortRepo(db)
	cohort := makeCohort("bat_dl_cb", 1, now)
	require.NoError(t, cohortRepo.Insert(ctx, cohort))
	receipt := domain.NewCallbackReceipt("cbk_rq1", cohort.ID, domain.CallbackTargetSupplyFactory, "organizer://VF/callback", `{"x":1}`, "sig", now)
	receipt.Status = domain.CallbackStatusFailed
	require.NoError(t, cbRepo.Insert(ctx, receipt))
	failure := domain.NewPermanentFailure("flr_rq1", "callback", "cbk_rq1", "max retries", 5, now)
	require.NoError(t, repo.Insert(ctx, failure))

	err := repo.Requeue(ctx, "flr_rq1", "callback", "cbk_rq1", now.Add(time.Minute))
	require.NoError(t, err)
	got, err := cbRepo.GetByID(ctx, "cbk_rq1")
	require.NoError(t, err)
	assert.Equal(t, domain.CallbackStatusPending, got.Status)
	assert.Nil(t, got.NextRetryAt, "next_retry_at cleared on requeue")
	gotFailure, err := repo.GetByID(ctx, "flr_rq1")
	require.NoError(t, err)
	assert.Equal(t, domain.FailureStatusManualRetryPending, gotFailure.Status)
}

func TestDeadLetterRepoRequeueResetsOperation(t *testing.T) {
	db, repo := newDeadLetterTestDB(t)
	ctx := context.Background()
	now := time.Now().UTC()
	cohortRepo := NewCohortRepo(db)
	operationRepo := NewOperationRepo(db)
	cohort := makeCohort("bat_dl_tk", 1, now)
	require.NoError(t, cohortRepo.Insert(ctx, cohort))
	operation := makeOperation("tsk_rq1", cohort.ID, now)
	operation.Status = domain.OperationStatusFailed
	operation.Error = "exhausted"
	require.NoError(t, operationRepo.Insert(ctx, operation))
	failure := domain.NewPermanentFailure("flr_rq2", "operation", "tsk_rq1", "max retries", 3, now)
	require.NoError(t, repo.Insert(ctx, failure))

	err := repo.Requeue(ctx, "flr_rq2", "operation", "tsk_rq1", now.Add(time.Minute))
	require.NoError(t, err)
	got, err := operationRepo.GetByID(ctx, "tsk_rq1")
	require.NoError(t, err)
	assert.Equal(t, domain.OperationStatusPending, got.Status)
}

func TestDeadLetterRepoRequeueRollsBackOnMissingCallback(t *testing.T) {
	_, repo := newDeadLetterTestDB(t)
	ctx := context.Background()
	now := time.Now().UTC()
	failure := domain.NewPermanentFailure("flr_rb1", "callback", "cbk_missing", "max retries", 5, now)
	require.NoError(t, repo.Insert(ctx, failure))
	err := repo.Requeue(ctx, "flr_rb1", "callback", "cbk_missing", now.Add(time.Minute))
	require.Error(t, err)
	assert.ErrorIs(t, err, domain.ErrPermanentFailure)
	got, err := repo.GetByID(ctx, "flr_rb1")
	require.NoError(t, err)
	assert.Equal(t, domain.FailureStatusDeadLetter, got.Status, "failure status unchanged after rollback")
}

func TestDeadLetterRepoRequeueRejectsTerminalFailure(t *testing.T) {
	db, repo := newDeadLetterTestDB(t)
	ctx := context.Background()
	now := time.Now().UTC()
	cbRepo := NewCallbackRepo(db)
	cohortRepo := NewCohortRepo(db)
	cohort := makeCohort("bat_dl_term", 1, now)
	require.NoError(t, cohortRepo.Insert(ctx, cohort))
	receipt := domain.NewCallbackReceipt("cbk_term", cohort.ID, domain.CallbackTargetSupplyFactory, "organizer://VF/cb", `{}`, "sig", now)
	require.NoError(t, cbRepo.Insert(ctx, receipt))
	failure := domain.NewPermanentFailure("flr_term", "callback", "cbk_term", "dead", 5, now)
	failure.MarkRetried(now)
	require.NoError(t, repo.Insert(ctx, failure))
	err := repo.Requeue(ctx, "flr_term", "callback", "cbk_term", now.Add(time.Minute))
	require.Error(t, err)
	assert.ErrorIs(t, err, domain.ErrPermanentFailure)
	got, err := cbRepo.GetByID(ctx, "cbk_term")
	require.NoError(t, err)
	assert.Equal(t, domain.CallbackStatusPending, got.Status, "callback status not reset since failure is terminal")
}

func TestDeadLetterRepoRequeueUnknownEntityType(t *testing.T) {
	_, repo := newDeadLetterTestDB(t)
	ctx := context.Background()
	now := time.Now().UTC()
	failure := domain.NewPermanentFailure("flr_unk", "widget", "w1", "dead", 5, now)
	require.NoError(t, repo.Insert(ctx, failure))
	err := repo.Requeue(ctx, "flr_unk", "widget", "w1", now.Add(time.Minute))
	require.Error(t, err)
	assert.Contains(t, err.Error(), "unknown entity type")
}

func TestDeadLetterRepoListPagination(t *testing.T) {
	_, repo := newDeadLetterTestDB(t)
	ctx := context.Background()
	now := time.Now().UTC()
	for i := 0; i < 5; i++ {
		f := domain.NewPermanentFailure("flr_p"+string(rune('1'+i)), "callback", "cbk_p"+string(rune('1'+i)), "e", 5, now)
		require.NoError(t, repo.Insert(ctx, f))
	}
	items, total, err := repo.List(ctx, "", 1, 2)
	require.NoError(t, err)
	assert.Equal(t, 5, total)
	assert.Len(t, items, 2)
	dead, _, err := repo.List(ctx, domain.FailureStatusDeadLetter, 1, 50)
	require.NoError(t, err)
	assert.Len(t, dead, 5)
}

func TestDeadLetterRepoSatisfiesInterface(t *testing.T) {
	// Smoke test that the concrete repo exposes all expected methods.
	db := newTestDB(t)
	runner := NewTxRunner(db)
	repo := NewDeadLetterRepo(db, runner)
	_ = repo.GetActiveByEntity
	_ = repo.Requeue
	_ = repo.Insert
	_ = repo.GetByID
	_ = repo.List
	assert.NotNil(t, repo)
	_ = errors.Is // keep import used
}
