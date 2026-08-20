package sqlite

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"skillflow/internal/domain"
)

func TestCallbackRepoInsertAndGet(t *testing.T) {
	db := newTestDB(t)
	repo := NewCallbackRepo(db)
	cohortRepo := NewCohortRepo(db)
	ctx := context.Background()
	require.NoError(t, cohortRepo.Insert(ctx, makeCohort("bat_c1", 1, time.Now().UTC())))
	now := time.Now().UTC()
	receipt := domain.NewCallbackReceipt(
		"cbk_001", "bat_c1", domain.CallbackTargetSupplyFactory,
		"organizer://VF001/callback", "payload", "sig", now,
	)
	require.NoError(t, repo.Insert(ctx, receipt))
	got, err := repo.GetByID(ctx, "cbk_001")
	require.NoError(t, err)
	assert.Equal(t, "cbk_001", got.ID)
	assert.Equal(t, domain.CallbackStatusPending, got.Status)
}

func TestCallbackRepoDuplicateCheck(t *testing.T) {
	db := newTestDB(t)
	repo := NewCallbackRepo(db)
	cohortRepo := NewCohortRepo(db)
	ctx := context.Background()
	require.NoError(t, cohortRepo.Insert(ctx, makeCohort("bat_dup", 1, time.Now().UTC())))
	now := time.Now().UTC()
	receipt := domain.NewCallbackReceipt(
		"cbk_dup", "bat_dup", domain.CallbackTargetSupplyFactory,
		"organizer://VF001/callback", "payload", "sig", now,
	)
	receipt.Status = domain.CallbackStatusSent
	require.NoError(t, repo.Insert(ctx, receipt))
	exists, err := repo.ExistsForCohort(ctx, "bat_dup", domain.CallbackTargetSupplyFactory)
	require.NoError(t, err)
	assert.True(t, exists)
	exists2, err := repo.ExistsForCohort(ctx, "bat_dup", domain.CallbackTargetAssemblyReceiver)
	require.NoError(t, err)
	assert.False(t, exists2)
}

func TestCallbackRepoListPendingRetry(t *testing.T) {
	db := newTestDB(t)
	repo := NewCallbackRepo(db)
	cohortRepo := NewCohortRepo(db)
	ctx := context.Background()
	require.NoError(t, cohortRepo.Insert(ctx, makeCohort("b1", 1, time.Now().UTC())))
	require.NoError(t, cohortRepo.Insert(ctx, makeCohort("b2", 2, time.Now().UTC())))
	require.NoError(t, cohortRepo.Insert(ctx, makeCohort("b3", 3, time.Now().UTC())))
	now := time.Now().UTC()
	past := now.Add(-time.Minute)
	future := now.Add(time.Minute)
	r1 := domain.NewCallbackReceipt("cbk_pr1", "b1", domain.CallbackTargetSupplyFactory, "a1", "p", "s", now)
	r1.Status = domain.CallbackStatusFailed
	r1.NextRetryAt = &past
	require.NoError(t, repo.Insert(ctx, r1))
	r2 := domain.NewCallbackReceipt("cbk_pr2", "b2", domain.CallbackTargetSupplyFactory, "a2", "p", "s", now)
	r2.Status = domain.CallbackStatusPending
	require.NoError(t, repo.Insert(ctx, r2))
	r3 := domain.NewCallbackReceipt("cbk_pr3", "b3", domain.CallbackTargetSupplyFactory, "a3", "p", "s", now)
	r3.Status = domain.CallbackStatusFailed
	r3.NextRetryAt = &future
	require.NoError(t, repo.Insert(ctx, r3))
	pending, err := repo.ListPendingRetry(ctx, now)
	require.NoError(t, err)
	assert.Len(t, pending, 2)
}

func TestCallbackRepoUpdate(t *testing.T) {
	db := newTestDB(t)
	repo := NewCallbackRepo(db)
	cohortRepo := NewCohortRepo(db)
	ctx := context.Background()
	require.NoError(t, cohortRepo.Insert(ctx, makeCohort("bat_up", 1, time.Now().UTC())))
	now := time.Now().UTC()
	receipt := domain.NewCallbackReceipt(
		"cbk_up", "bat_up", domain.CallbackTargetAssemblyReceiver,
		"addr", "payload", "sig", now,
	)
	require.NoError(t, repo.Insert(ctx, receipt))
	receipt.Status = domain.CallbackStatusSent
	receipt.Attempts = 1
	require.NoError(t, repo.Update(ctx, receipt))
	got, err := repo.GetByID(ctx, "cbk_up")
	require.NoError(t, err)
	assert.Equal(t, domain.CallbackStatusSent, got.Status)
	assert.Equal(t, 1, got.Attempts)
}
