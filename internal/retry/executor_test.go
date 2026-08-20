package retry

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestExecutorSucceedsOnFirstAttempt(t *testing.T) {
	p, _ := NewPolicy(3, 10*time.Millisecond, 100*time.Millisecond, WithJitter(JitterNone))
	ex := NewExecutor(p, NoSleepSleeper{})
	var calls int32
	out := ex.Run(context.Background(), func(ctx context.Context, attempt int) error {
		atomic.AddInt32(&calls, 1)
		return nil
	})
	assert.True(t, out.Succeeded())
	assert.NoError(t, out.Err)
	assert.Equal(t, 1, out.Attempts)
	assert.Equal(t, int32(1), atomic.LoadInt32(&calls))
}

func TestExecutorRetriesUntilSuccess(t *testing.T) {
	p, _ := NewPolicy(5, 10*time.Millisecond, 100*time.Millisecond, WithJitter(JitterNone))
	ex := NewExecutor(p, NoSleepSleeper{})
	var calls int32
	out := ex.Run(context.Background(), func(ctx context.Context, attempt int) error {
		n := atomic.AddInt32(&calls, 1)
		if n < 3 {
			return errors.New("transient")
		}
		return nil
	})
	assert.True(t, out.Succeeded())
	assert.Equal(t, 3, out.Attempts)
	assert.Equal(t, int32(3), atomic.LoadInt32(&calls))
}

func TestExecutorExhaustsAttempts(t *testing.T) {
	p, _ := NewPolicy(3, 10*time.Millisecond, 100*time.Millisecond, WithJitter(JitterNone))
	ex := NewExecutor(p, NoSleepSleeper{})
	var calls int32
	out := ex.Run(context.Background(), func(ctx context.Context, attempt int) error {
		atomic.AddInt32(&calls, 1)
		return errors.New("always fails")
	})
	assert.False(t, out.Succeeded())
	assert.Error(t, out.Err)
	assert.Equal(t, 3, out.Attempts)
	assert.Equal(t, int32(3), atomic.LoadInt32(&calls))
	assert.Contains(t, out.Err.Error(), "exhausted after 3 attempts")
}

func TestExecutorStopsOnPermanentError(t *testing.T) {
	p, _ := NewPolicy(5, 10*time.Millisecond, 100*time.Millisecond, WithJitter(JitterNone))
	ex := NewExecutor(p, NoSleepSleeper{})
	var calls int32
	permErr := errors.New("bad request body")
	out := ex.Run(context.Background(), func(ctx context.Context, attempt int) error {
		atomic.AddInt32(&calls, 1)
		return Permanent(permErr)
	})
	assert.False(t, out.Succeeded())
	assert.Equal(t, 1, out.Attempts)
	assert.Equal(t, int32(1), atomic.LoadInt32(&calls))
	assert.True(t, IsPermanent(out.Err))
	assert.ErrorIs(t, out.Err, permErr)
}

func TestExecutorRespectsContextCancellation(t *testing.T) {
	p, _ := NewPolicy(10, 100*time.Millisecond, time.Second, WithJitter(JitterNone))
	ex := NewExecutor(p, NoSleepSleeper{})
	ctx, cancel := context.WithCancel(context.Background())
	var calls int32
	doneCh := make(chan struct{})
	go func() {
		out := ex.Run(ctx, func(ctx context.Context, attempt int) error {
			atomic.AddInt32(&calls, 1)
			return errors.New("fail")
		})
		assert.ErrorIs(t, out.Err, context.Canceled)
		close(doneCh)
	}()
	cancel()
	select {
	case <-doneCh:
	case <-time.After(2 * time.Second):
		t.Fatal("executor did not return after context cancel")
	}
}

func TestExecutorBackoffRecorded(t *testing.T) {
	p, _ := NewPolicy(3, 100*time.Millisecond, 500*time.Millisecond, WithJitter(JitterNone))
	ex := NewExecutor(p, NoSleepSleeper{})
	out := ex.Run(context.Background(), func(ctx context.Context, attempt int) error {
		return errors.New("fail")
	})
	assert.False(t, out.Succeeded())
	assert.Greater(t, int64(out.LastBackoff), int64(0))
}

func TestSystemSleeperRespectsContext(t *testing.T) {
	s := SystemSleeper{}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	err := s.Sleep(ctx, time.Second)
	assert.ErrorIs(t, err, context.Canceled)
}

func TestSystemSleeperCompletes(t *testing.T) {
	s := SystemSleeper{}
	start := time.Now()
	err := s.Sleep(context.Background(), 20*time.Millisecond)
	require.NoError(t, err)
	assert.GreaterOrEqual(t, time.Since(start), 15*time.Millisecond)
}

func TestRunFuncReturnsErrorOnly(t *testing.T) {
	p, _ := NewPolicy(2, 5*time.Millisecond, 50*time.Millisecond, WithJitter(JitterNone))
	ex := NewExecutor(p, NoSleepSleeper{})
	err := ex.RunFunc(context.Background(), func(ctx context.Context, attempt int) error {
		return errors.New("nope")
	})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "exhausted")
}

func TestPublic16ExecutorStopsOnPermanentError(t *testing.T) {
	p, _ := NewPolicy(5, 10*time.Millisecond, 100*time.Millisecond, WithJitter(JitterNone))
	ex := NewExecutor(p, NoSleepSleeper{})
	var calls int32
	permErr := errors.New("bad request body")
	out := ex.Run(context.Background(), func(ctx context.Context, attempt int) error {
		atomic.AddInt32(&calls, 1)
		return Permanent(permErr)
	})
	assert.False(t, out.Succeeded())
	assert.Equal(t, 1, out.Attempts)
	assert.Equal(t, int32(1), atomic.LoadInt32(&calls))
	assert.True(t, IsPermanent(out.Err))
	assert.ErrorIs(t, out.Err, permErr)
}

func TestPublic426Public16ExecutorStopsOnPermanentError(t *testing.T) {
	p, _ := NewPolicy(5, 10*time.Millisecond, 100*time.Millisecond, WithJitter(JitterNone))
	ex := NewExecutor(p, NoSleepSleeper{})
	var calls int32
	permErr := errors.New("bad request body")
	out := ex.Run(context.Background(), func(ctx context.Context, attempt int) error {
		atomic.AddInt32(&calls, 1)
		return Permanent(permErr)
	})
	assert.False(t, out.Succeeded())
	assert.Equal(t, 1, out.Attempts)
	assert.Equal(t, int32(1), atomic.LoadInt32(&calls))
	assert.True(t, IsPermanent(out.Err))
	assert.ErrorIs(t, out.Err, permErr)
}
