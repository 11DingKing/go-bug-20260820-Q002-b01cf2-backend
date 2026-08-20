package service

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"skillflow/internal/domain"
)

func TestIncidentIsolateCreatesRecord(t *testing.T) {
	env := newTestEnv(t)
	defer env.close()
	ctx := context.Background()
	svc := env.newIncidentSvc()
	require.NoError(t, env.cohortRepo.Insert(ctx, domain.NewCohort("bat_q1", "rp", "VF", "AF", 1, 1, testBaseTime, testBaseTime, domain.PriorityNormal)))
	part, err := svc.Isolate(ctx, "bat_q1", "", domain.IncidentReasonFormatIncomplete, "bad format")
	require.NoError(t, err)
	assert.Equal(t, domain.IncidentStatusIsolated, part.Status)
	assert.Equal(t, "bat_q1", part.CohortID)
}

func TestIncidentFullLifecycle(t *testing.T) {
	env := newTestEnv(t)
	defer env.close()
	ctx := context.Background()
	svc := env.newIncidentSvc()
	require.NoError(t, env.cohortRepo.Insert(ctx, domain.NewCohort("bat_q2", "rp", "VF", "AF", 1, 1, testBaseTime, testBaseTime, domain.PriorityNormal)))
	part, err := svc.Isolate(ctx, "bat_q2", "", domain.IncidentReasonMismatched, "mismatch")
	require.NoError(t, err)
	notified, err := svc.Notify(ctx, part.ID)
	require.NoError(t, err)
	assert.Equal(t, domain.IncidentStatusNotified, notified.Status)
	allowed, err := svc.AllowRerecovery(ctx, part.ID)
	require.NoError(t, err)
	assert.Equal(t, domain.IncidentStatusRerecoveryAllowed, allowed.Status)
	fixed, err := svc.MarkFixed(ctx, part.ID)
	require.NoError(t, err)
	assert.Equal(t, domain.IncidentStatusFixed, fixed.Status)
	assert.True(t, fixed.IsTerminal())
}

func TestIncidentList(t *testing.T) {
	env := newTestEnv(t)
	defer env.close()
	ctx := context.Background()
	svc := env.newIncidentSvc()
	require.NoError(t, env.cohortRepo.Insert(ctx, domain.NewCohort("bat_ql", "rp", "VF", "AF", 1, 1, testBaseTime, testBaseTime, domain.PriorityNormal)))
	for i := 0; i < 3; i++ {
		_, err := svc.Isolate(ctx, "bat_ql", "", domain.IncidentReasonChecksumFailed, "fail")
		require.NoError(t, err)
	}
	parts, total, err := svc.List(ctx, domain.IncidentStatusIsolated, 1, 10)
	require.NoError(t, err)
	assert.Equal(t, 3, total)
	assert.Len(t, parts, 3)
}
