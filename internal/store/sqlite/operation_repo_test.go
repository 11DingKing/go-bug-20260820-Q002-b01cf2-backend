package sqlite

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"skillflow/internal/domain"
)

func TestOperationRepoInsertAndGet(t *testing.T) {
	db := newTestDB(t)
	repo := NewOperationRepo(db)
	ctx := context.Background()
	now := time.Now().UTC()
	cohortRepo := NewCohortRepo(db)
	cohort := makeCohort("bat_t1", 1, now)
	require.NoError(t, cohortRepo.Insert(ctx, cohort))
	operation := makeOperation("tsk_001", "bat_t1", now)
	require.NoError(t, repo.Insert(ctx, operation))
	got, err := repo.GetByID(ctx, "tsk_001")
	require.NoError(t, err)
	assert.Equal(t, "tsk_001", got.ID)
	assert.Equal(t, "bat_t1", got.CohortID)
	assert.Equal(t, domain.OperationStatusPending, got.Status)
}

func TestOperationRepoClaimNextAtomically(t *testing.T) {
	db := newTestDB(t)
	repo := NewOperationRepo(db)
	ctx := context.Background()
	now := time.Now().UTC()
	cohortRepo := NewCohortRepo(db)
	cohort := makeCohort("bat_claim", 1, now)
	require.NoError(t, cohortRepo.Insert(ctx, cohort))
	operation := makeOperation("tsk_claim", "bat_claim", now)
	require.NoError(t, repo.Insert(ctx, operation))
	claimed, err := repo.ClaimNext(ctx, "exec1", 5*time.Minute, now)
	require.NoError(t, err)
	require.NotNil(t, claimed)
	assert.Equal(t, domain.OperationStatusClaimed, claimed.Status)
	assert.Equal(t, "exec1", claimed.Assignee)
}

func TestOperationRepoClaimNextReturnsNilWhenEmpty(t *testing.T) {
	db := newTestDB(t)
	repo := NewOperationRepo(db)
	ctx := context.Background()
	now := time.Now().UTC()
	claimed, err := repo.ClaimNext(ctx, "exec1", 5*time.Minute, now)
	require.NoError(t, err)
	assert.Nil(t, claimed)
}

func TestOperationRepoListExpired(t *testing.T) {
	db := newTestDB(t)
	repo := NewOperationRepo(db)
	ctx := context.Background()
	now := time.Now().UTC()
	cohortRepo := NewCohortRepo(db)
	cohort := makeCohort("bat_exp", 1, now)
	require.NoError(t, cohortRepo.Insert(ctx, cohort))
	operation := makeOperation("tsk_exp", "bat_exp", now)
	operation.Status = domain.OperationStatusClaimed
	operation.Assignee = "exec1"
	expiry := now.Add(-time.Minute)
	operation.LeaseExpiry = &expiry
	operation.ClaimedAt = &now
	require.NoError(t, repo.Insert(ctx, operation))
	expired, err := repo.ListExpired(ctx, now)
	require.NoError(t, err)
	assert.Len(t, expired, 1)
}

func TestOperationRepoUpdate(t *testing.T) {
	db := newTestDB(t)
	repo := NewOperationRepo(db)
	ctx := context.Background()
	now := time.Now().UTC()
	cohortRepo := NewCohortRepo(db)
	cohort := makeCohort("bat_up", 1, now)
	require.NoError(t, cohortRepo.Insert(ctx, cohort))
	operation := makeOperation("tsk_up", "bat_up", now)
	require.NoError(t, repo.Insert(ctx, operation))
	operation.Status = domain.OperationStatusCompleted
	operation.Result = "done"
	operation.CompletedAt = &now
	operation.UpdatedAt = now
	require.NoError(t, repo.Update(ctx, operation))
	got, err := repo.GetByID(ctx, "tsk_up")
	require.NoError(t, err)
	assert.Equal(t, domain.OperationStatusCompleted, got.Status)
	assert.Equal(t, "done", got.Result)
}

func TestOperationRepoListByCohort(t *testing.T) {
	db := newTestDB(t)
	repo := NewOperationRepo(db)
	ctx := context.Background()
	now := time.Now().UTC()
	cohortRepo := NewCohortRepo(db)
	cohort := makeCohort("bat_lb", 1, now)
	require.NoError(t, cohortRepo.Insert(ctx, cohort))
	for i := 1; i <= 3; i++ {
		operation := makeOperation("tsk_lb"+itoa2(i), "bat_lb", now)
		require.NoError(t, repo.Insert(ctx, operation))
	}
	operations, err := repo.ListByCohort(ctx, "bat_lb")
	require.NoError(t, err)
	assert.Len(t, operations, 3)
}

func TestOperationRepoClaimNextSkipsFutureRetry(t *testing.T) {
	db := newTestDB(t)
	repo := NewOperationRepo(db)
	ctx := context.Background()
	now := time.Now().UTC()
	cohortRepo := NewCohortRepo(db)
	cohort := makeCohort("bat_backoff", 1, now)
	require.NoError(t, cohortRepo.Insert(ctx, cohort))
	operation := makeOperation("tsk_backoff", "bat_backoff", now)
	future := now.Add(10 * time.Second)
	operation.NextRetryAt = &future
	require.NoError(t, repo.Insert(ctx, operation))
	claimed, err := repo.ClaimNext(ctx, "exec1", 5*time.Minute, now)
	require.NoError(t, err)
	assert.Nil(t, claimed, "operation with future next_retry_at should not be claimed")
}

func TestOperationRepoClaimNextClaimsAfterRetryDue(t *testing.T) {
	db := newTestDB(t)
	repo := NewOperationRepo(db)
	ctx := context.Background()
	now := time.Now().UTC()
	cohortRepo := NewCohortRepo(db)
	cohort := makeCohort("bat_due", 1, now)
	require.NoError(t, cohortRepo.Insert(ctx, cohort))
	operation := makeOperation("tsk_due", "bat_due", now)
	past := now.Add(-time.Second)
	operation.NextRetryAt = &past
	require.NoError(t, repo.Insert(ctx, operation))
	claimed, err := repo.ClaimNext(ctx, "exec1", 5*time.Minute, now)
	require.NoError(t, err)
	require.NotNil(t, claimed)
	assert.Equal(t, "tsk_due", claimed.ID)
}

func TestOperationRepoUpdatePersistsNextRetryAt(t *testing.T) {
	db := newTestDB(t)
	repo := NewOperationRepo(db)
	ctx := context.Background()
	now := time.Now().UTC()
	cohortRepo := NewCohortRepo(db)
	cohort := makeCohort("bat_persist", 1, now)
	require.NoError(t, cohortRepo.Insert(ctx, cohort))
	operation := makeOperation("tsk_persist", "bat_persist", now)
	require.NoError(t, repo.Insert(ctx, operation))
	future := now.Add(30 * time.Second)
	operation.NextRetryAt = &future
	require.NoError(t, repo.Update(ctx, operation))
	got, err := repo.GetByID(ctx, "tsk_persist")
	require.NoError(t, err)
	require.NotNil(t, got.NextRetryAt)
	assert.InDelta(t, future.Unix(), got.NextRetryAt.Unix(), 1)
}
