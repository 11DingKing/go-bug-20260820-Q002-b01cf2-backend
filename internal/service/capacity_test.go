package service

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"skillflow/internal/domain"
)

var testBaseTime = time.Date(2026, 8, 19, 8, 0, 0, 0, time.UTC)

func TestCapacityAdmitWhenUnderLimit(t *testing.T) {
	env := newTestEnv(t)
	defer env.close()
	ctx := context.Background()
	svc := env.newCapacitySvc(10, 5)
	cohort := domain.NewCohort("bat_q1", "rp", "VF", "AF", 1, 1, testBaseTime, testBaseTime, domain.PriorityNormal)
	require.NoError(t, env.cohortRepo.Insert(ctx, cohort))
	result, err := svc.CheckAndAdmit(ctx, "bat_q1", domain.PriorityNormal)
	require.NoError(t, err)
	assert.Equal(t, domain.CapacityDecisionAdmitted, result.Decision)
	usage, _ := svc.GetUsage(ctx)
	assert.Equal(t, 1, usage.Used)
}

func TestCapacityQueueWhenOverLimit(t *testing.T) {
	env := newTestEnv(t)
	defer env.close()
	ctx := context.Background()
	svc := env.newCapacitySvc(2, 5)
	for i := 1; i <= 2; i++ {
		cohort := domain.NewCohort("bat_qf"+itoa3(i), "rp", "VF", "AF", i, i, testBaseTime, testBaseTime, domain.PriorityNormal)
		require.NoError(t, env.cohortRepo.Insert(ctx, cohort))
		result, err := svc.CheckAndAdmit(ctx, cohort.ID, domain.PriorityNormal)
		require.NoError(t, err)
		assert.Equal(t, domain.CapacityDecisionAdmitted, result.Decision)
	}
	cohort3 := domain.NewCohort("bat_qf3", "rp", "VF", "AF", 3, 3, testBaseTime, testBaseTime, domain.PriorityNormal)
	require.NoError(t, env.cohortRepo.Insert(ctx, cohort3))
	result, err := svc.CheckAndAdmit(ctx, "bat_qf3", domain.PriorityNormal)
	require.NoError(t, err)
	assert.Equal(t, domain.CapacityDecisionQueued, result.Decision)
	assert.Equal(t, 1, result.Position)
}

func TestCapacityRejectWhenQueueFull(t *testing.T) {
	env := newTestEnv(t)
	defer env.close()
	ctx := context.Background()
	svc := env.newCapacitySvc(1, 2)
	cohort := domain.NewCohort("bat_qr1", "rp", "VF", "AF", 1, 1, testBaseTime, testBaseTime, domain.PriorityNormal)
	require.NoError(t, env.cohortRepo.Insert(ctx, cohort))
	r, _ := svc.CheckAndAdmit(ctx, "bat_qr1", domain.PriorityNormal)
	assert.Equal(t, domain.CapacityDecisionAdmitted, r.Decision)
	for i := 2; i <= 3; i++ {
		b := domain.NewCohort("bat_qr"+itoa3(i), "rp", "VF", "AF", i, i, testBaseTime, testBaseTime, domain.PriorityNormal)
		require.NoError(t, env.cohortRepo.Insert(ctx, b))
		r, _ = svc.CheckAndAdmit(ctx, b.ID, domain.PriorityNormal)
		assert.Equal(t, domain.CapacityDecisionQueued, r.Decision)
	}
	b4 := domain.NewCohort("bat_qr4", "rp", "VF", "AF", 4, 4, testBaseTime, testBaseTime, domain.PriorityNormal)
	require.NoError(t, env.cohortRepo.Insert(ctx, b4))
	r, _ = svc.CheckAndAdmit(ctx, "bat_qr4", domain.PriorityNormal)
	assert.Equal(t, domain.CapacityDecisionRejected, r.Decision)
}

func TestCapacityProcessQueueFreesCapacity(t *testing.T) {
	env := newTestEnv(t)
	defer env.close()
	ctx := context.Background()
	svc := env.newCapacitySvc(1, 5)
	b1 := domain.NewCohort("bat_qp1", "rp", "VF", "AF", 1, 1, testBaseTime, testBaseTime, domain.PriorityNormal)
	require.NoError(t, env.cohortRepo.Insert(ctx, b1))
	r, _ := svc.CheckAndAdmit(ctx, "bat_qp1", domain.PriorityNormal)
	assert.Equal(t, domain.CapacityDecisionAdmitted, r.Decision)
	b2 := domain.NewCohort("bat_qp2", "rp", "VF", "AF", 2, 2, testBaseTime, testBaseTime, domain.PriorityNormal)
	require.NoError(t, env.cohortRepo.Insert(ctx, b2))
	r, _ = svc.CheckAndAdmit(ctx, "bat_qp2", domain.PriorityNormal)
	assert.Equal(t, domain.CapacityDecisionQueued, r.Decision)
	usage, _ := svc.GetUsage(ctx)
	assert.Equal(t, 1, usage.Queued)
	usage.Used = 0
	require.NoError(t, env.capacityRepo.Upsert(ctx, usage))
	admitted, err := svc.ProcessQueue(ctx)
	require.NoError(t, err)
	assert.Equal(t, 1, admitted)
	usage, _ = svc.GetUsage(ctx)
	assert.Equal(t, 0, usage.Queued)
	assert.Equal(t, 1, usage.Used)
}

func TestCapacityGetUsage(t *testing.T) {
	env := newTestEnv(t)
	defer env.close()
	ctx := context.Background()
	svc := env.newCapacitySvc(100, 10)
	usage, err := svc.GetUsage(ctx)
	require.NoError(t, err)
	assert.Equal(t, 0, usage.Used)
	assert.Equal(t, 100, usage.Limit)
	assert.Equal(t, 0, usage.Queued)
}

func itoa3(n int) string {
	if n == 0 {
		return "0"
	}
	s := ""
	for n > 0 {
		s = string(rune('0'+n%10)) + s
		n /= 10
	}
	return s
}
