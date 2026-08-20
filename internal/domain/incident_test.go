package domain

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestIncidentStatusTransitionValid(t *testing.T) {
	cases := []struct {
		from, to IncidentStatus
		valid    bool
	}{
		{IncidentStatusIsolated, IncidentStatusNotified, true},
		{IncidentStatusNotified, IncidentStatusRerecoveryAllowed, true},
		{IncidentStatusRerecoveryAllowed, IncidentStatusFixed, true},
		{IncidentStatusIsolated, IncidentStatusFixed, false},
		{IncidentStatusIsolated, IncidentStatusRerecoveryAllowed, false},
		{IncidentStatusFixed, IncidentStatusIsolated, false},
	}
	for _, tc := range cases {
		got := CanTransitionIncident(tc.from, tc.to)
		assert.Equal(t, tc.valid, got, "transition %s -> %s", tc.from, tc.to)
	}
}

func TestIncidentNotifyRejectsAlreadyNotified(t *testing.T) {
	now := time.Now()
	q := NewIsolatedPart("q1", "b1", "d1", IncidentReasonFormatIncomplete, "bad", now)
	err := q.Notify(now)
	require.NoError(t, err)
	err = q.Notify(now)
	assert.Error(t, err)
}

func TestIncidentFullLifecycle(t *testing.T) {
	now := time.Now()
	q := NewIsolatedPart("q1", "b1", "d1", IncidentReasonMismatched, "mismatch", now)
	err := q.Notify(now.Add(time.Minute))
	require.NoError(t, err)
	err = q.AllowRerecovery(now.Add(2 * time.Minute))
	require.NoError(t, err)
	err = q.MarkFixed(now.Add(3 * time.Minute))
	require.NoError(t, err)
	assert.True(t, q.IsTerminal())
	assert.Equal(t, 1, q.RetryCount)
}

func TestIncidentValidateRejectsEmpty(t *testing.T) {
	q := &IsolatedPart{}
	err := q.Validate()
	require.Error(t, err)
}
