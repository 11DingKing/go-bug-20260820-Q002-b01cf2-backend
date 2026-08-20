package service

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"skillflow/internal/domain"
)

func TestRescheduleAndEnterByTrainingSeq(t *testing.T) {
	env := newTestEnv(t)
	defer env.close()
	ctx := context.Background()
	svc := env.newRescheduleSvc()
	for i := 3; i >= 1; i-- {
		cohort := domain.NewCohort(
			"bat_re"+itoa3(i), "rp", "VF", "AF",
			i, 4-i,
			testBaseTime.Add(time.Duration(i)*time.Hour),
			testBaseTime.Add(time.Duration(4-i)*time.Hour),
			domain.PriorityNormal,
		)
		cohort.Status = domain.CohortStatusVerified
		require.NoError(t, env.cohortRepo.Insert(ctx, cohort))
	}
	result, err := svc.RescheduleAndEnter(ctx)
	require.NoError(t, err)
	assert.Equal(t, 3, result.EnteredCount)
	entries, _, err := env.qualificationRepo.List(ctx, 1, 10)
	require.NoError(t, err)
	assert.Len(t, entries, 3)
	assert.Equal(t, 1, entries[0].EntrySeq)
	assert.Equal(t, 2, entries[1].EntrySeq)
	assert.Equal(t, 3, entries[2].EntrySeq)
}

func TestRescheduleLateCohortFlagged(t *testing.T) {
	env := newTestEnv(t)
	defer env.close()
	ctx := context.Background()
	svc := env.newRescheduleSvc()
	early := domain.NewCohort("bat_late1", "rp", "VF", "AF", 1, 1, testBaseTime, testBaseTime, domain.PriorityNormal)
	early.Status = domain.CohortStatusVerified
	early.EventTime = testBaseTime
	require.NoError(t, env.cohortRepo.Insert(ctx, early))
	_, err := svc.RescheduleAndEnter(ctx)
	require.NoError(t, err)
	late := domain.NewCohort("bat_late2", "rp", "VF", "AF", 2, 2, testBaseTime.Add(-2*time.Hour), testBaseTime.Add(time.Hour), domain.PriorityNormal)
	late.Status = domain.CohortStatusVerified
	require.NoError(t, env.cohortRepo.Insert(ctx, late))
	result, err := svc.RescheduleAndEnter(ctx)
	require.NoError(t, err)
	assert.Equal(t, 1, result.EnteredCount)
	assert.Equal(t, 1, result.LateCount)
}

func TestRescheduleIdempotentReplaySkipsExisting(t *testing.T) {
	env := newTestEnv(t)
	defer env.close()
	ctx := context.Background()
	svc := env.newRescheduleSvc()
	cohort := domain.NewCohort("bat_idem", "rp", "VF", "AF", 1, 1, testBaseTime, testBaseTime, domain.PriorityNormal)
	cohort.Status = domain.CohortStatusVerified
	require.NoError(t, env.cohortRepo.Insert(ctx, cohort))
	r1, err := svc.RescheduleAndEnter(ctx)
	require.NoError(t, err)
	assert.Equal(t, 1, r1.EnteredCount)
	cohort2, _ := env.cohortRepo.GetByID(ctx, "bat_idem")
	cohort2.Status = domain.CohortStatusVerified
	require.NoError(t, env.cohortRepo.UpdateStatus(ctx, "bat_idem", domain.CohortStatusVerified, env.clock.Now()))
	r2, err := svc.RescheduleAndEnter(ctx)
	require.NoError(t, err)
	assert.Equal(t, 1, r2.SkippedCount)
	assert.Equal(t, 0, r2.EnteredCount)
	entries, _, _ := env.qualificationRepo.List(ctx, 1, 10)
	assert.Len(t, entries, 1, "replay must not create duplicate entries")
}

func TestRescheduleEmptyPendingReturnsZero(t *testing.T) {
	env := newTestEnv(t)
	defer env.close()
	ctx := context.Background()
	svc := env.newRescheduleSvc()
	result, err := svc.RescheduleAndEnter(ctx)
	require.NoError(t, err)
	assert.Equal(t, 0, result.EnteredCount)
}

func TestRescheduleWatermarkAdvances(t *testing.T) {
	env := newTestEnv(t)
	defer env.close()
	ctx := context.Background()
	svc := env.newRescheduleSvc()
	assert.True(t, svc.GetWatermark().IsZero())
	cohort := domain.NewCohort("bat_wm", "rp", "VF", "AF", 1, 1, testBaseTime, testBaseTime, domain.PriorityNormal)
	cohort.Status = domain.CohortStatusVerified
	require.NoError(t, env.cohortRepo.Insert(ctx, cohort))
	_, err := svc.RescheduleAndEnter(ctx)
	require.NoError(t, err)
	assert.False(t, svc.GetWatermark().IsZero())
}
