package domain

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestPermanentFailureLifecycle(t *testing.T) {
	now := time.Now()
	f := NewPermanentFailure("f1", "callback", "c1", "timeout", 5, now)
	assert.Equal(t, FailureStatusDeadLetter, f.Status)
	assert.False(t, f.IsTerminal())
	f.MarkManualRetry(now.Add(time.Minute))
	assert.Equal(t, FailureStatusManualRetryPending, f.Status)
	f.MarkRetried(now.Add(2 * time.Minute))
	assert.Equal(t, FailureStatusRetried, f.Status)
	assert.True(t, f.IsTerminal())
}

func TestPermanentFailureValidate(t *testing.T) {
	f := &PermanentFailure{}
	err := f.Validate()
	require.Error(t, err)
	f2 := &PermanentFailure{ID: "f1", EntityType: "callback", EntityID: "c1"}
	err = f2.Validate()
	require.NoError(t, err)
}
