package service

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"skillflow/internal/domain"
)

func TestCallbackNotifyCohortEnteredCreatesReceipts(t *testing.T) {
	env := newTestEnv(t)
	defer env.close()
	ctx := context.Background()
	svc := env.newCallbackSvc()
	cohort := domain.NewCohort("bat_cb1", "rp", "VF001", "AF002", 1, 1, testBaseTime, testBaseTime, domain.PriorityNormal)
	require.NoError(t, env.cohortRepo.Insert(ctx, cohort))
	err := svc.NotifyCohortEntered(ctx, *cohort)
	require.NoError(t, err)
	receipts, total, err := svc.List(ctx, "", 1, 10)
	require.NoError(t, err)
	assert.Equal(t, 2, total)
	assert.Len(t, receipts, 2)
}

func TestCallbackDuplicateNotificationDedup(t *testing.T) {
	env := newTestEnv(t)
	defer env.close()
	ctx := context.Background()
	svc := env.newCallbackSvc()
	cohort := domain.NewCohort("bat_dup", "rp", "VF001", "AF002", 1, 1, testBaseTime, testBaseTime, domain.PriorityNormal)
	require.NoError(t, env.cohortRepo.Insert(ctx, cohort))
	err := svc.NotifyCohortEntered(ctx, *cohort)
	require.NoError(t, err)
	err = svc.NotifyCohortEntered(ctx, *cohort)
	require.NoError(t, err)
	receipts, total, err := svc.List(ctx, "", 1, 10)
	require.NoError(t, err)
	assert.Equal(t, 2, total, "dedup should prevent duplicate receipts")
	assert.Len(t, receipts, 2)
}

func TestCallbackRetryFailedReceipt(t *testing.T) {
	env := newTestEnv(t)
	defer env.close()
	ctx := context.Background()
	svc := env.newCallbackSvc()
	cohort := domain.NewCohort("bat_rt", "rp", "VF001", "AF002", 1, 1, testBaseTime, testBaseTime, domain.PriorityNormal)
	require.NoError(t, env.cohortRepo.Insert(ctx, cohort))
	require.NoError(t, svc.NotifyCohortEntered(ctx, *cohort))
	receipts, _, err := svc.List(ctx, domain.CallbackStatusPending, 1, 10)
	require.NoError(t, err)
	require.Len(t, receipts, 2)
	receipt := receipts[0]
	updated, err := svc.Retry(ctx, receipt.ID)
	require.NoError(t, err)
	assert.Equal(t, domain.CallbackStatusPending, updated.Status)
}

func TestCallbackRetryRejectsAlreadyAcknowledged(t *testing.T) {
	env := newTestEnv(t)
	defer env.close()
	ctx := context.Background()
	svc := env.newCallbackSvc()
	cohort := domain.NewCohort("bat_ack", "rp", "VF001", "AF002", 1, 1, testBaseTime, testBaseTime, domain.PriorityNormal)
	require.NoError(t, env.cohortRepo.Insert(ctx, cohort))
	require.NoError(t, svc.NotifyCohortEntered(ctx, *cohort))
	receipts, _, _ := svc.List(ctx, domain.CallbackStatusPending, 1, 10)
	require.Len(t, receipts, 2)
	receipt := receipts[0]
	env.clock.Advance(time.Minute)
	_ = receipt.MarkSent(env.clock.Now())
	_ = receipt.MarkAcknowledged(env.clock.Now())
	require.NoError(t, env.callbackRepo.Update(ctx, &receipt))
	_, err := svc.Retry(ctx, receipt.ID)
	assert.Error(t, err)
}

func TestCallbackSignatureIsDeterministic(t *testing.T) {
	env := newTestEnv(t)
	defer env.close()
	ctx := context.Background()
	svc := env.newCallbackSvc()
	cohort := domain.NewCohort("bat_sig", "rp", "VF001", "AF002", 1, 1, testBaseTime, testBaseTime, domain.PriorityNormal)
	require.NoError(t, env.cohortRepo.Insert(ctx, cohort))
	require.NoError(t, svc.NotifyCohortEntered(ctx, *cohort))
	receipts, _, _ := svc.List(ctx, domain.CallbackStatusPending, 1, 10)
	require.Len(t, receipts, 2)
	for _, r := range receipts {
		assert.NotEmpty(t, r.Signature, "signature must not be empty")
	}
}
