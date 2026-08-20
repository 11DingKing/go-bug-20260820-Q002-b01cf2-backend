package service

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"skillflow/internal/domain"
)

func TestSchedulePendingCreatesOperations(t *testing.T) {
	env := newTestEnv(t)
	defer env.close()
	ctx := context.Background()
	svc := env.newScheduleSvc(5 * time.Minute)
	for i := 1; i <= 3; i++ {
		cohort := domain.NewCohort("bat_sp"+itoa3(i), "rp", "VF", "AF", i, i, testBaseTime, testBaseTime, domain.PriorityNormal)
		cohort.Status = domain.CohortStatusQueued
		require.NoError(t, env.cohortRepo.Insert(ctx, cohort))
	}
	created, err := svc.SchedulePending(ctx)
	require.NoError(t, err)
	assert.Equal(t, 3, created)
	pending, _ := env.operationRepo.CountByStatus(ctx, domain.OperationStatusPending)
	assert.Equal(t, 3, pending)
}

func TestSchedulePendingSkipsCohortWithActiveOperation(t *testing.T) {
	env := newTestEnv(t)
	defer env.close()
	ctx := context.Background()
	svc := env.newScheduleSvc(5 * time.Minute)
	cohort := domain.NewCohort("bat_skip_operation", "rp", "VF", "AF", 1, 1, testBaseTime, testBaseTime, domain.PriorityNormal)
	cohort.Status = domain.CohortStatusQueued
	require.NoError(t, env.cohortRepo.Insert(ctx, cohort))
	operation := domain.NewExecutionOperation("tsk_existing", cohort.ID, testBaseTime)
	require.NoError(t, env.operationRepo.Insert(ctx, operation))
	created, err := svc.SchedulePending(ctx)
	require.NoError(t, err)
	assert.Equal(t, 0, created)
}

func TestScheduleAssignOperation(t *testing.T) {
	env := newTestEnv(t)
	defer env.close()
	ctx := context.Background()
	svc := env.newScheduleSvc(5 * time.Minute)
	cohort := domain.NewCohort("bat_assign", "rp", "VF", "AF", 1, 1, testBaseTime, testBaseTime, domain.PriorityNormal)
	cohort.Status = domain.CohortStatusQueued
	require.NoError(t, env.cohortRepo.Insert(ctx, cohort))
	_, err := svc.SchedulePending(ctx)
	require.NoError(t, err)
	operation, err := svc.AssignOperation(ctx, "exec1")
	require.NoError(t, err)
	require.NotNil(t, operation)
	assert.Equal(t, domain.OperationStatusClaimed, operation.Status)
	assert.Equal(t, "exec1", operation.Assignee)
}

func TestScheduleAssignOperationEmpty(t *testing.T) {
	env := newTestEnv(t)
	defer env.close()
	ctx := context.Background()
	svc := env.newScheduleSvc(5 * time.Minute)
	operation, err := svc.AssignOperation(ctx, "exec1")
	require.NoError(t, err)
	assert.Nil(t, operation)
}

func TestScheduleReclaimExpired(t *testing.T) {
	env := newTestEnv(t)
	defer env.close()
	ctx := context.Background()
	svc := env.newScheduleSvc(5 * time.Minute)
	cohort := domain.NewCohort("bat_reclaim", "rp", "VF", "AF", 1, 1, testBaseTime, testBaseTime, domain.PriorityNormal)
	cohort.Status = domain.CohortStatusProcessing
	require.NoError(t, env.cohortRepo.Insert(ctx, cohort))
	operation := domain.NewExecutionOperation("tsk_reclaim", cohort.ID, testBaseTime)
	operation.Status = domain.OperationStatusClaimed
	operation.Assignee = "exec1"
	expiry := testBaseTime.Add(-time.Minute)
	operation.LeaseExpiry = &expiry
	operation.ClaimedAt = &testBaseTime
	operation.AttemptCount = 1
	require.NoError(t, env.operationRepo.Insert(ctx, operation))
	reclaimed, err := svc.ReclaimExpired(ctx)
	require.NoError(t, err)
	assert.Len(t, reclaimed, 1)
	got, _ := env.operationRepo.GetByID(ctx, "tsk_reclaim")
	assert.Equal(t, domain.OperationStatusPending, got.Status)
}

func TestScheduleCompleteOperation(t *testing.T) {
	env := newTestEnv(t)
	defer env.close()
	ctx := context.Background()
	svc := env.newScheduleSvc(5 * time.Minute)
	cohort := domain.NewCohort("bat_complete", "rp", "VF", "AF", 1, 1, testBaseTime, testBaseTime, domain.PriorityNormal)
	cohort.Status = domain.CohortStatusQueued
	require.NoError(t, env.cohortRepo.Insert(ctx, cohort))
	_, err := svc.SchedulePending(ctx)
	require.NoError(t, err)
	operation, err := svc.AssignOperation(ctx, "exec1")
	require.NoError(t, err)
	require.NotNil(t, operation)
	completed, err := svc.CompleteOperation(ctx, operation.ID, "done")
	require.NoError(t, err)
	assert.Equal(t, domain.OperationStatusCompleted, completed.Status)
}
