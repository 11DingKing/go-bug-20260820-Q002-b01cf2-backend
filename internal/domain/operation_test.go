package domain

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestOperationStatusTransitionValid(t *testing.T) {
	cases := []struct {
		from, to OperationStatus
		valid    bool
	}{
		{OperationStatusPending, OperationStatusClaimed, true},
		{OperationStatusClaimed, OperationStatusCompleted, true},
		{OperationStatusClaimed, OperationStatusTimeoutReclaimed, true},
		{OperationStatusClaimed, OperationStatusPreempted, true},
		{OperationStatusClaimed, OperationStatusFailed, true},
		{OperationStatusTimeoutReclaimed, OperationStatusPending, true},
		{OperationStatusPreempted, OperationStatusPending, true},
		{OperationStatusPending, OperationStatusCompleted, false},
		{OperationStatusCompleted, OperationStatusClaimed, false},
		{OperationStatusCompleted, OperationStatusPending, false},
		{OperationStatusFailed, OperationStatusPending, false},
	}
	for _, tc := range cases {
		got := CanTransitionOperation(tc.from, tc.to)
		assert.Equal(t, tc.valid, got, "transition %s -> %s", tc.from, tc.to)
	}
}

func TestOperationClaimRejectsInvalidTransition(t *testing.T) {
	operation := &ExecutionOperation{Status: OperationStatusCompleted}
	err := operation.Claim("exec1", 5*time.Minute, time.Now())
	require.Error(t, err)
}

func TestOperationClaimSetsLease(t *testing.T) {
	now := time.Now()
	operation := NewExecutionOperation("t1", "b1", now)
	err := operation.Claim("exec1", 5*time.Minute, now)
	require.NoError(t, err)
	assert.Equal(t, OperationStatusClaimed, operation.Status)
	assert.Equal(t, "exec1", operation.Assignee)
	require.NotNil(t, operation.LeaseExpiry)
	assert.Equal(t, now.Add(5*time.Minute), *operation.LeaseExpiry)
	assert.Equal(t, 1, operation.AttemptCount)
}

func TestOperationCompleteRejectsUnclaimed(t *testing.T) {
	operation := NewExecutionOperation("t1", "b1", time.Now())
	err := operation.Complete("done", time.Now())
	require.Error(t, err)
}

func TestOperationReclaim(t *testing.T) {
	now := time.Now()
	operation := NewExecutionOperation("t1", "b1", now)
	_ = operation.Claim("exec1", 5*time.Minute, now)
	err := operation.Reclaim(now.Add(10 * time.Minute))
	require.NoError(t, err)
	assert.Equal(t, OperationStatusTimeoutReclaimed, operation.Status)
	assert.Empty(t, operation.Assignee)
	assert.Nil(t, operation.LeaseExpiry)
}

func TestOperationRependingAfterReclaim(t *testing.T) {
	now := time.Now()
	operation := NewExecutionOperation("t1", "b1", now)
	_ = operation.Claim("exec1", 5*time.Minute, now)
	_ = operation.Reclaim(now.Add(10 * time.Minute))
	err := operation.Repending(now.Add(11 * time.Minute))
	require.NoError(t, err)
	assert.Equal(t, OperationStatusPending, operation.Status)
}

func TestOperationIsLeaseExpired(t *testing.T) {
	now := time.Now()
	operation := NewExecutionOperation("t1", "b1", now)
	_ = operation.Claim("exec1", 5*time.Minute, now)
	assert.False(t, operation.IsLeaseExpired(now))
	assert.True(t, operation.IsLeaseExpired(now.Add(6*time.Minute)))
}

func TestOperationIsTerminal(t *testing.T) {
	assert.True(t, (&ExecutionOperation{Status: OperationStatusCompleted}).IsTerminal())
	assert.True(t, (&ExecutionOperation{Status: OperationStatusFailed}).IsTerminal())
	assert.False(t, (&ExecutionOperation{Status: OperationStatusClaimed}).IsTerminal())
}

func TestOperationFail(t *testing.T) {
	now := time.Now()
	operation := NewExecutionOperation("t1", "b1", now)
	_ = operation.Claim("exec1", 5*time.Minute, now)
	err := operation.Fail("network error", now)
	require.NoError(t, err)
	assert.Equal(t, OperationStatusFailed, operation.Status)
	assert.Equal(t, "network error", operation.Error)
}

func TestOperationFailAfterReclaimAllowed(t *testing.T) {
	now := time.Now()
	operation := NewExecutionOperation("t1", "b1", now)
	require.NoError(t, operation.Claim("exec1", 5*time.Minute, now))
	require.NoError(t, operation.Reclaim(now.Add(10*time.Minute)))
	err := operation.Fail("max retries exceeded", now.Add(11*time.Minute))
	require.NoError(t, err)
	assert.Equal(t, OperationStatusFailed, operation.Status)
}

func TestOperationReclaimToFailedTransitionValid(t *testing.T) {
	assert.True(t, CanTransitionOperation(OperationStatusTimeoutReclaimed, OperationStatusFailed))
	assert.True(t, CanTransitionOperation(OperationStatusTimeoutReclaimed, OperationStatusPending))
}
