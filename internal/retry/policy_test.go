package retry

import (
	"math/rand"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNewPolicyValidatesMaxAttempts(t *testing.T) {
	_, err := NewPolicy(0, time.Second, time.Minute)
	assert.Error(t, err)
}

func TestNewPolicyValidatesIntervals(t *testing.T) {
	_, err := NewPolicy(3, 0, time.Minute)
	assert.Error(t, err)
	_, err = NewPolicy(3, time.Second, 0)
	assert.Error(t, err)
	_, err = NewPolicy(3, time.Minute, time.Second)
	assert.Error(t, err)
}

func TestNewPolicyDefaults(t *testing.T) {
	p, err := NewPolicy(4, 100*time.Millisecond, time.Second)
	require.NoError(t, err)
	assert.Equal(t, 4, p.MaxAttempts)
	assert.InDelta(t, 2.0, p.Multiplier, 0.001)
	assert.Equal(t, JitterFull, p.Jitter)
	assert.InDelta(t, 0.5, p.RandomizationFact, 0.001)
	assert.NotNil(t, p.rng)
}

func TestNewPolicyOptions(t *testing.T) {
	rng := rand.New(rand.NewSource(42))
	p, err := NewPolicy(5, 100*time.Millisecond, time.Second,
		WithJitter(JitterNone),
		WithRandomizationFactor(0.2),
		WithRNG(rng),
	)
	require.NoError(t, err)
	assert.Equal(t, JitterNone, p.Jitter)
	assert.InDelta(t, 0.2, p.RandomizationFact, 0.001)
	assert.Same(t, rng, p.rng)
}

func TestBaseIntervalGrowsExponentially(t *testing.T) {
	p, err := NewPolicy(10, 100*time.Millisecond, 10*time.Second, WithJitter(JitterNone))
	require.NoError(t, err)
	assert.Equal(t, 100*time.Millisecond, p.BaseInterval(0))
	assert.Equal(t, 200*time.Millisecond, p.BaseInterval(1))
	assert.Equal(t, 400*time.Millisecond, p.BaseInterval(2))
	assert.Equal(t, 800*time.Millisecond, p.BaseInterval(3))
}

func TestBaseIntervalCapsAtMax(t *testing.T) {
	p, err := NewPolicy(10, 100*time.Millisecond, 500*time.Millisecond, WithJitter(JitterNone))
	require.NoError(t, err)
	assert.Equal(t, 100*time.Millisecond, p.BaseInterval(0))
	assert.Equal(t, 200*time.Millisecond, p.BaseInterval(1))
	assert.Equal(t, 400*time.Millisecond, p.BaseInterval(2))
	assert.Equal(t, 500*time.Millisecond, p.BaseInterval(3))
	assert.Equal(t, 500*time.Millisecond, p.BaseInterval(4))
}

func TestNextBackoffNoneIsDeterministic(t *testing.T) {
	p, err := NewPolicy(5, 100*time.Millisecond, time.Second, WithJitter(JitterNone))
	require.NoError(t, err)
	for i := 0; i < 3; i++ {
		assert.Equal(t, p.BaseInterval(i), p.NextBackoff(i))
	}
}

func TestNextBackoffFullJitterBounds(t *testing.T) {
	p, err := NewPolicy(5, 100*time.Millisecond, time.Second,
		WithJitter(JitterFull), WithRNG(rand.New(rand.NewSource(1))))
	require.NoError(t, err)
	for attempt := 0; attempt < 4; attempt++ {
		base := p.BaseInterval(attempt)
		got := p.NextBackoff(attempt)
		assert.GreaterOrEqual(t, int64(got), int64(0))
		assert.LessOrEqual(t, int64(got), int64(base))
	}
}

func TestNextBackoffEqualJitterBounds(t *testing.T) {
	p, err := NewPolicy(5, 100*time.Millisecond, time.Second,
		WithJitter(JitterEqual), WithRNG(rand.New(rand.NewSource(7))))
	require.NoError(t, err)
	for attempt := 0; attempt < 4; attempt++ {
		base := p.BaseInterval(attempt)
		half := base / 2
		got := p.NextBackoff(attempt)
		assert.GreaterOrEqual(t, int64(got), int64(half))
		assert.LessOrEqual(t, int64(got), int64(base))
	}
}

func TestNextBackoffDecorrelatedJitterBounds(t *testing.T) {
	p, err := NewPolicy(5, 100*time.Millisecond, time.Second,
		WithJitter(JitterDecorrelated), WithRandomizationFactor(0.5),
		WithRNG(rand.New(rand.NewSource(99))))
	require.NoError(t, err)
	base := p.BaseInterval(2)
	low := time.Duration(float64(base) * 0.5)
	for i := 0; i < 50; i++ {
		got := p.NextBackoff(2)
		assert.GreaterOrEqual(t, int64(got), int64(low))
		assert.LessOrEqual(t, int64(got), int64(base))
	}
}

func TestShouldContinueAndExhausted(t *testing.T) {
	p, err := NewPolicy(3, 100*time.Millisecond, time.Second, WithJitter(JitterNone))
	require.NoError(t, err)
	assert.True(t, p.ShouldContinue(0))
	assert.True(t, p.ShouldContinue(1))
	assert.True(t, p.ShouldContinue(2))
	assert.False(t, p.ShouldContinue(3))
	assert.False(t, p.IsExhausted(2))
	assert.True(t, p.IsExhausted(3))
	assert.Equal(t, 2, p.AttemptsRemaining(1))
	assert.Equal(t, 0, p.AttemptsRemaining(5))
}

func TestValidateRejectsInvalidPolicy(t *testing.T) {
	p := &Policy{MaxAttempts: 0}
	assert.Error(t, p.Validate())
	p = &Policy{MaxAttempts: 3, InitialInterval: 0}
	assert.Error(t, p.Validate())
	p = &Policy{MaxAttempts: 3, InitialInterval: time.Second, MaxInterval: 0}
	assert.Error(t, p.Validate())
	p = &Policy{MaxAttempts: 3, InitialInterval: time.Second, MaxInterval: 100 * time.Millisecond}
	assert.Error(t, p.Validate())
}

func TestMustNewPolicyPanicsOnError(t *testing.T) {
	assert.Panics(t, func() {
		MustNewPolicy(0, time.Second, time.Second)
	})
}

func TestNextBackoffNegativeAttemptClamped(t *testing.T) {
	p, err := NewPolicy(5, 100*time.Millisecond, time.Second, WithJitter(JitterNone))
	require.NoError(t, err)
	assert.Equal(t, p.BaseInterval(0), p.BaseInterval(-5))
}
