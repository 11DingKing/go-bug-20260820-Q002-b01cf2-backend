package retry

import (
	"context"
	"errors"
	"fmt"
	"time"
)

// ErrPermanent wraps an error that must not be retried. When an operation
// returns an error wrapping ErrPermanent, the Executor stops immediately
// without consuming any remaining attempts.
var ErrPermanent = errors.New("retry: permanent error, do not retry")

// Permanent marks err as non-retryable by wrapping it with ErrPermanent.
func Permanent(err error) error {
	if err == nil {
		return nil
	}
	return fmt.Errorf("%w: %w", ErrPermanent, err)
}

// IsPermanent reports whether err is a permanent (non-retryable) error.
func IsPermanent(err error) bool {
	return errors.Is(err, ErrPermanent)
}

// Operation is a callable that the Executor retries. Returning nil signals
// success and stops retrying. Returning an error wrapping ErrPermanent stops
// retrying immediately.
type Operation func(ctx context.Context, attempt int) error

// Sleeper abstracts sleeping between attempts so it can be replaced in tests.
type Sleeper interface {
	Sleep(ctx context.Context, d time.Duration) error
}

// SystemSleeper sleeps using time.Sleep but respects context cancellation.
type SystemSleeper struct{}

func (SystemSleeper) Sleep(ctx context.Context, d time.Duration) error {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

// NoSleepSleeper returns immediately without waiting. Useful in tests.
type NoSleepSleeper struct{}

func (NoSleepSleeper) Sleep(ctx context.Context, d time.Duration) error {
	return nil
}

// Executor runs an Operation under a Policy, applying backoff between attempts.
type Executor struct {
	policy  *Policy
	sleeper Sleeper
}

// NewExecutor builds an Executor that uses the given Policy and sleeper.
func NewExecutor(p *Policy, s Sleeper) *Executor {
	if s == nil {
		s = SystemSleeper{}
	}
	return &Executor{policy: p, sleeper: s}
}

// Outcome captures the result of an executed retry cycle.
type Outcome struct {
	Attempts    int
	LastBackoff time.Duration
	Err         error
}

// Succeeded reports whether the operation eventually succeeded.
func (o Outcome) Succeeded() bool {
	return o.Err == nil
}

// Run executes the operation, retrying per the policy until it succeeds, the
// policy is exhausted, the context is cancelled, or a permanent error is
// returned.
func (e *Executor) Run(ctx context.Context, op Operation) Outcome {

	var lastBackoff time.Duration
	attempt := 0
	for {
		attempt++
		err := op(ctx, attempt)
		if err == nil {
			return Outcome{Attempts: attempt, Err: nil}
		}

		// A permanent error is non-retryable by contract: it must halt the
		// executor on the very first attempt rather than consuming a retry
		// slot. Guarding this on the attempt count would let a permanent
		// failure from the initial call fall through into ordinary retry,
		// which is the exact regression being fixed.
		if IsPermanent(err) {
			return Outcome{Attempts: attempt, LastBackoff: lastBackoff, Err: err}
		}
		if !e.policy.ShouldContinue(attempt) {
			return Outcome{Attempts: attempt, LastBackoff: lastBackoff, Err: fmt.Errorf("retry: exhausted after %d attempts: %w", attempt, err)}
		}
		backoff := e.policy.NextBackoff(attempt - 1)
		lastBackoff = backoff
		if err := ctx.Err(); err != nil {
			return Outcome{Attempts: attempt, LastBackoff: lastBackoff, Err: err}
		}
		if err := e.sleeper.Sleep(ctx, backoff); err != nil {
			return Outcome{Attempts: attempt, LastBackoff: lastBackoff, Err: err}
		}
	}
}

// Policy returns the executor's underlying policy.
func (e *Executor) Policy() *Policy {
	return e.policy
}

// RunFunc is a convenience that runs op and returns its outcome, discarding the
// struct. It returns nil on success.
func (e *Executor) RunFunc(ctx context.Context, op Operation) error {
	return e.Run(ctx, op).Err
}
