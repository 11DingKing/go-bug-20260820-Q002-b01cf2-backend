package domain

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCallbackStatusTransitionValid(t *testing.T) {
	cases := []struct {
		from, to CallbackStatus
		valid    bool
	}{
		{CallbackStatusPending, CallbackStatusSent, true},
		{CallbackStatusPending, CallbackStatusFailed, true},
		{CallbackStatusPending, CallbackStatusDeduped, true},
		{CallbackStatusSent, CallbackStatusAcknowledged, true},
		{CallbackStatusSent, CallbackStatusFailed, true},
		{CallbackStatusFailed, CallbackStatusPending, true},
		{CallbackStatusAcknowledged, CallbackStatusSent, false},
		{CallbackStatusSent, CallbackStatusDeduped, false},
		{CallbackStatusDeduped, CallbackStatusPending, false},
	}
	for _, tc := range cases {
		got := CanTransitionCallback(tc.from, tc.to)
		assert.Equal(t, tc.valid, got, "transition %s -> %s", tc.from, tc.to)
	}

}

func TestCallbackMarkSent(t *testing.T) {
	now := time.Now()
	c := NewCallbackReceipt("c1", "b1", CallbackTargetSupplyFactory, "addr", "payload", "sig", now)
	err := c.MarkSent(now)
	require.NoError(t, err)
	assert.Equal(t, CallbackStatusSent, c.Status)
	assert.Equal(t, 1, c.Attempts)
}

func TestCallbackMarkFailedSetsNextRetry(t *testing.T) {
	now := time.Now()
	next := now.Add(time.Minute)
	c := NewCallbackReceipt("c1", "b1", CallbackTargetSupplyFactory, "addr", "payload", "sig", now)
	err := c.MarkSent(now)
	require.NoError(t, err)
	err = c.MarkFailed("timeout", &next, now.Add(time.Second))
	require.NoError(t, err)
	assert.Equal(t, CallbackStatusFailed, c.Status)
	assert.Equal(t, "timeout", c.LastError)
	require.NotNil(t, c.NextRetryAt)
}

func TestCallbackRependingAfterFailure(t *testing.T) {
	now := time.Now()
	c := NewCallbackReceipt("c1", "b1", CallbackTargetSupplyFactory, "addr", "payload", "sig", now)
	_ = c.MarkSent(now)
	next := now.Add(time.Minute)
	_ = c.MarkFailed("err", &next, now)
	err := c.Repending(now.Add(2 * time.Minute))
	require.NoError(t, err)
	assert.Equal(t, CallbackStatusPending, c.Status)
	assert.Nil(t, c.NextRetryAt)
}

func TestCallbackIsTerminal(t *testing.T) {
	assert.True(t, (&CallbackReceipt{Status: CallbackStatusAcknowledged}).IsTerminal())
	assert.True(t, (&CallbackReceipt{Status: CallbackStatusDeduped}).IsTerminal())
	assert.False(t, (&CallbackReceipt{Status: CallbackStatusPending}).IsTerminal())
}

func TestCallbackValidateRejectsEmpty(t *testing.T) {
	c := &CallbackReceipt{}
	err := c.Validate()
	require.Error(t, err)
}

func TestCallbackBuryTransitionsToBuried(t *testing.T) {
	now := time.Now()
	c := NewCallbackReceipt("c1", "b1", CallbackTargetSupplyFactory, "addr", "payload", "sig", now)
	err := c.Bury(now)
	require.NoError(t, err)
	assert.Equal(t, CallbackStatusBuried, c.Status)
	assert.Nil(t, c.NextRetryAt)
}

func TestCallbackBuryFromFailedAllowed(t *testing.T) {
	now := time.Now()
	c := NewCallbackReceipt("c1", "b1", CallbackTargetSupplyFactory, "addr", "payload", "sig", now)
	_ = c.MarkSent(now)
	next := now.Add(time.Minute)
	_ = c.MarkFailed("err", &next, now)
	err := c.Bury(now.Add(2 * time.Minute))
	require.NoError(t, err)
	assert.Equal(t, CallbackStatusBuried, c.Status)
}

func TestCallbackBuriedIsTerminal(t *testing.T) {
	assert.True(t, (&CallbackReceipt{Status: CallbackStatusBuried}).IsTerminal())
}

func TestCallbackRefailureIncrementsAttempts(t *testing.T) {
	now := time.Now()
	c := NewCallbackReceipt("c1", "b1", CallbackTargetSupplyFactory, "addr", "payload", "sig", now)
	next := now.Add(time.Minute)
	require.NoError(t, c.MarkFailed("first", &next, now))
	require.NoError(t, c.MarkFailed("second", &next, now.Add(time.Second)))
	assert.Equal(t, 2, c.Attempts, "re-failure should increment attempts")
}

func TestCallbackBuriedCanRepend(t *testing.T) {
	now := time.Now()
	c := NewCallbackReceipt("c1", "b1", CallbackTargetSupplyFactory, "addr", "payload", "sig", now)
	require.NoError(t, c.Bury(now))
	err := c.Repending(now.Add(time.Minute))
	require.NoError(t, err)
	assert.Equal(t, CallbackStatusPending, c.Status)
}
