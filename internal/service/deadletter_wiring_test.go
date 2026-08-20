package service

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"skillflow/internal/domain"
	"skillflow/internal/retry"
)

type recordingBurier struct {
	buried []buryRecord
}

type buryRecord struct {
	EntityType string
	EntityID   string
	LastError  string
	Attempts   int
}

func (r *recordingBurier) Bury(ctx context.Context, entityType, entityID, lastError string, attempts int) error {
	r.buried = append(r.buried, buryRecord{entityType, entityID, lastError, attempts})
	return nil
}

type failingCallbackSender struct{}

func (failingCallbackSender) Send(ctx context.Context, targetAddr string, payload []byte, signature string) error {
	return errors.New("connection refused")
}

func newCallbackSvcWithBury(env *testEnv, maxRetries int, burier DeadLetterBurier) *CallbackService {
	policy := retry.MustNewPolicy(maxRetries+1, 50*time.Millisecond, 200*time.Millisecond, retry.WithJitter(retry.JitterNone))
	return NewCallbackService(
		env.callbackRepo, env.idGen, env.clock, "secret", maxRetries,
		50*time.Millisecond, 200*time.Millisecond, failingCallbackSender{},
	).WithRetryPolicy(policy).WithDeadLetter(burier)
}

func TestCallbackDispatchBuriesOnExhaustion(t *testing.T) {
	env := newTestEnv(t)
	defer env.close()
	ctx := context.Background()
	burier := &recordingBurier{}
	svc := newCallbackSvcWithBury(env, 2, burier)
	cohort := domain.NewCohort("bat_exh", "rp", "VF001", "AF002", 1, 1, testBaseTime, testBaseTime, domain.PriorityNormal)
	require.NoError(t, env.cohortRepo.Insert(ctx, cohort))
	require.NoError(t, svc.NotifyCohortEntered(ctx, *cohort))
	receipts, _, err := svc.List(ctx, domain.CallbackStatusPending, 1, 10)
	require.NoError(t, err)
	require.Len(t, receipts, 2)

	for i := 0; i < 5; i++ {
		env.clock.Advance(1 * time.Second)
		sent, failed, err := svc.DispatchPending(ctx)
		require.NoError(t, err)
		_ = sent
		_ = failed
	}
	assert.NotEmpty(t, burier.buried, "dead letters should be recorded after exhaustion")
	for _, b := range burier.buried {
		assert.Equal(t, "callback", b.EntityType)
		assert.Equal(t, "max retries exceeded", b.LastError)
		assert.GreaterOrEqual(t, b.Attempts, 2)
	}
	buriedReceipts, _, err := svc.List(ctx, domain.CallbackStatusBuried, 1, 10)
	require.NoError(t, err)
	assert.Len(t, buriedReceipts, 2, "both receipts should be buried")
}

func TestCallbackDispatchDedupBury(t *testing.T) {
	env := newTestEnv(t)
	defer env.close()
	ctx := context.Background()
	burier := &recordingBurier{}
	svc := newCallbackSvcWithBury(env, 1, burier)
	cohort := domain.NewCohort("bat_dedup_exh", "rp", "VF001", "AF002", 1, 1, testBaseTime, testBaseTime, domain.PriorityNormal)
	require.NoError(t, env.cohortRepo.Insert(ctx, cohort))
	require.NoError(t, svc.NotifyCohortEntered(ctx, *cohort))
	env.clock.Advance(1 * time.Second)
	_, _, _ = svc.DispatchPending(ctx)
	env.clock.Advance(1 * time.Second)
	_, _, _ = svc.DispatchPending(ctx)
	require.NotEmpty(t, burier.buried)
	assert.Len(t, burier.buried, 2, "one bury per receipt, no duplicates despite multiple dispatch cycles")
}

func TestCallbackBuryUsesJitterBackoff(t *testing.T) {
	env := newTestEnv(t)
	defer env.close()
	ctx := context.Background()
	burier := &recordingBurier{}
	policy := retry.MustNewPolicy(3, 100*time.Millisecond, 1*time.Second, retry.WithJitter(retry.JitterFull))
	svc := NewCallbackService(
		env.callbackRepo, env.idGen, env.clock, "secret", 3,
		100*time.Millisecond, 1*time.Second, failingCallbackSender{},
	).WithRetryPolicy(policy).WithDeadLetter(burier)
	cohort := domain.NewCohort("bat_jit", "rp", "VF001", "AF002", 1, 1, testBaseTime, testBaseTime, domain.PriorityNormal)
	require.NoError(t, env.cohortRepo.Insert(ctx, cohort))
	require.NoError(t, svc.NotifyCohortEntered(ctx, *cohort))
	env.clock.Advance(1 * time.Second)
	_, _, err := svc.DispatchPending(ctx)
	require.NoError(t, err)
	receipts, _, err := svc.List(ctx, domain.CallbackStatusFailed, 1, 10)
	require.NoError(t, err)
	for _, r := range receipts {
		assert.NotNil(t, r.NextRetryAt, "next retry scheduled with jitter backoff")
		assert.LessOrEqual(t, r.NextRetryAt.Sub(testBaseTime.Add(time.Second)).Nanoseconds(), int64(time.Second))
	}
}

func TestScheduleReclaimBuriesExhaustedOperation(t *testing.T) {
	env := newTestEnv(t)
	defer env.close()
	ctx := context.Background()
	burier := &recordingBurier{}
	svc := NewScheduleService(env.cohortRepo, env.operationRepo, env.idGen, env.clock, 5*time.Minute, 2, env.logger).WithDeadLetter(burier)
	cohort := domain.NewCohort("bat_sch_bury", "rp", "VF", "AF", 1, 1, env.clock.Now(), env.clock.Now(), domain.PriorityNormal)
	cohort.Status = domain.CohortStatusProcessing
	require.NoError(t, env.cohortRepo.Insert(ctx, cohort))
	operation := domain.NewExecutionOperation("tsk_sch_bury", cohort.ID, env.clock.Now())
	operation.Status = domain.OperationStatusClaimed
	operation.Assignee = "exec1"
	operation.AttemptCount = 2
	expiry := env.clock.Now().Add(-time.Minute)
	operation.LeaseExpiry = &expiry
	operation.ClaimedAt = &expiry
	require.NoError(t, env.operationRepo.Insert(ctx, operation))
	reclaimed, err := svc.ReclaimExpired(ctx)
	require.NoError(t, err)
	require.Len(t, reclaimed, 1)
	got, err := env.operationRepo.GetByID(ctx, "tsk_sch_bury")
	require.NoError(t, err)
	assert.Equal(t, domain.OperationStatusFailed, got.Status)
	require.Len(t, burier.buried, 1)
	assert.Equal(t, "operation", burier.buried[0].EntityType)
	assert.Equal(t, "tsk_sch_bury", burier.buried[0].EntityID)
	assert.Equal(t, 2, burier.buried[0].Attempts)
}

func TestScheduleReclaimDoesNotBuryPendingOperation(t *testing.T) {
	env := newTestEnv(t)
	defer env.close()
	ctx := context.Background()
	burier := &recordingBurier{}
	svc := NewScheduleService(env.cohortRepo, env.operationRepo, env.idGen, env.clock, 5*time.Minute, 2, env.logger).WithDeadLetter(burier)
	cohort := domain.NewCohort("bat_sch_ok", "rp", "VF", "AF", 1, 1, env.clock.Now(), env.clock.Now(), domain.PriorityNormal)
	cohort.Status = domain.CohortStatusProcessing
	require.NoError(t, env.cohortRepo.Insert(ctx, cohort))
	operation := domain.NewExecutionOperation("tsk_sch_ok", cohort.ID, env.clock.Now())
	operation.Status = domain.OperationStatusClaimed
	operation.Assignee = "exec1"
	operation.AttemptCount = 1
	expiry := env.clock.Now().Add(-time.Minute)
	operation.LeaseExpiry = &expiry
	operation.ClaimedAt = &expiry
	require.NoError(t, env.operationRepo.Insert(ctx, operation))
	reclaimed, err := svc.ReclaimExpired(ctx)
	require.NoError(t, err)
	require.Len(t, reclaimed, 1)
	assert.Empty(t, burier.buried, "operation below retry limit should not be buried")
	got, err := env.operationRepo.GetByID(ctx, "tsk_sch_ok")
	require.NoError(t, err)
	assert.Equal(t, domain.OperationStatusPending, got.Status, "operation repended not buried")
}

func TestScheduleReclaimSetsBackoffOnRepending(t *testing.T) {
	env := newTestEnv(t)
	defer env.close()
	ctx := context.Background()
	policy := retry.MustNewPolicy(4, 2*time.Second, 30*time.Second, retry.WithJitter(retry.JitterNone))
	svc := NewScheduleService(env.cohortRepo, env.operationRepo, env.idGen, env.clock, 5*time.Minute, 3, env.logger).
		WithRetryPolicy(policy)
	cohort := domain.NewCohort("bat_backoff", "rp", "VF", "AF", 1, 1, env.clock.Now(), env.clock.Now(), domain.PriorityNormal)
	cohort.Status = domain.CohortStatusProcessing
	require.NoError(t, env.cohortRepo.Insert(ctx, cohort))
	operation := domain.NewExecutionOperation("tsk_backoff", cohort.ID, env.clock.Now())
	operation.Status = domain.OperationStatusClaimed
	operation.Assignee = "exec1"
	operation.AttemptCount = 1
	expiry := env.clock.Now().Add(-time.Minute)
	operation.LeaseExpiry = &expiry
	operation.ClaimedAt = &expiry
	require.NoError(t, env.operationRepo.Insert(ctx, operation))
	reclaimed, err := svc.ReclaimExpired(ctx)
	require.NoError(t, err)
	require.Len(t, reclaimed, 1)
	got, err := env.operationRepo.GetByID(ctx, "tsk_backoff")
	require.NoError(t, err)
	assert.Equal(t, domain.OperationStatusPending, got.Status)
	require.NotNil(t, got.NextRetryAt, "backoff next_retry_at should be set")
	assert.True(t, got.NextRetryAt.After(env.clock.Now()), "next_retry_at should be in the future")
	// ClaimNext should skip the operation while backoff is active
	claimed, err := env.operationRepo.ClaimNext(ctx, "exec2", 5*time.Minute, env.clock.Now())
	require.NoError(t, err)
	assert.Nil(t, claimed, "operation in backoff should not be claimable")
	// After advancing past backoff, it becomes claimable
	env.clock.Advance(5 * time.Second)
	claimed, err = env.operationRepo.ClaimNext(ctx, "exec2", 5*time.Minute, env.clock.Now())
	require.NoError(t, err)
	require.NotNil(t, claimed)
	assert.Equal(t, "tsk_backoff", claimed.ID)
}

func TestScheduleReclaimWithoutPolicyRependsImmediately(t *testing.T) {
	env := newTestEnv(t)
	defer env.close()
	ctx := context.Background()
	svc := NewScheduleService(env.cohortRepo, env.operationRepo, env.idGen, env.clock, 5*time.Minute, 3, env.logger)
	cohort := domain.NewCohort("bat_nobackoff", "rp", "VF", "AF", 1, 1, env.clock.Now(), env.clock.Now(), domain.PriorityNormal)
	cohort.Status = domain.CohortStatusProcessing
	require.NoError(t, env.cohortRepo.Insert(ctx, cohort))
	operation := domain.NewExecutionOperation("tsk_nobackoff", cohort.ID, env.clock.Now())
	operation.Status = domain.OperationStatusClaimed
	operation.Assignee = "exec1"
	operation.AttemptCount = 1
	expiry := env.clock.Now().Add(-time.Minute)
	operation.LeaseExpiry = &expiry
	operation.ClaimedAt = &expiry
	require.NoError(t, env.operationRepo.Insert(ctx, operation))
	_, err := svc.ReclaimExpired(ctx)
	require.NoError(t, err)
	got, err := env.operationRepo.GetByID(ctx, "tsk_nobackoff")
	require.NoError(t, err)
	assert.Equal(t, domain.OperationStatusPending, got.Status)
	assert.Nil(t, got.NextRetryAt, "without policy, next_retry_at should be nil")
	claimed, err := env.operationRepo.ClaimNext(ctx, "exec2", 5*time.Minute, env.clock.Now())
	require.NoError(t, err)
	require.NotNil(t, claimed, "without backoff, operation is immediately claimable")
}

func TestPublic44ScheduleReclaimBuriesExhaustedOperation(t *testing.T) {
	env := newTestEnv(t)
	defer env.close()
	ctx := context.Background()
	burier := &recordingBurier{}
	svc := NewScheduleService(env.cohortRepo, env.operationRepo, env.idGen, env.clock, 5*time.Minute, 2, env.logger).WithDeadLetter(burier)
	cohort := domain.NewCohort("bat_sch_bury", "rp", "VF", "AF", 1, 1, env.clock.Now(), env.clock.Now(), domain.PriorityNormal)
	cohort.Status = domain.CohortStatusProcessing
	require.NoError(t, env.cohortRepo.Insert(ctx, cohort))
	operation := domain.NewExecutionOperation("tsk_sch_bury", cohort.ID, env.clock.Now())
	operation.Status = domain.OperationStatusClaimed
	operation.Assignee = "exec1"
	operation.AttemptCount = 2
	expiry := env.clock.Now().Add(-time.Minute)
	operation.LeaseExpiry = &expiry
	operation.ClaimedAt = &expiry
	require.NoError(t, env.operationRepo.Insert(ctx, operation))
	reclaimed, err := svc.ReclaimExpired(ctx)
	require.NoError(t, err)
	require.Len(t, reclaimed, 1)
	got, err := env.operationRepo.GetByID(ctx, "tsk_sch_bury")
	require.NoError(t, err)
	assert.Equal(t, domain.OperationStatusFailed, got.Status)
	require.Len(t, burier.buried, 1)
	assert.Equal(t, "operation", burier.buried[0].EntityType)
	assert.Equal(t, "tsk_sch_bury", burier.buried[0].EntityID)
	assert.Equal(t, 2, burier.buried[0].Attempts)
}
