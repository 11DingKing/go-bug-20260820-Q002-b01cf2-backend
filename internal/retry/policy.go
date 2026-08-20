package retry

import (
	"fmt"
	"math"
	"math/rand"
	"time"
)

// JitterStrategy controls how randomness is applied to the base backoff
// interval produced by a Policy. The strategies follow the well-known
// "Exponential Backoff And Jitter" taxonomy (AWS Architecture Blog).
type JitterStrategy string

const (
	// JitterNone applies no randomness: backoff grows purely exponentially.
	JitterNone JitterStrategy = "none"
	// JitterFull picks a uniformly random value in [0, base].
	JitterFull JitterStrategy = "full"
	// JitterEqual picks a uniformly random value in [base/2, base].
	JitterEqual JitterStrategy = "equal"
	// JitterDecorrelated uses the previous backoff to compute the next one,
	// producing a smoother spread than full jitter.
	JitterDecorrelated JitterStrategy = "decorrelated"
)

// Policy describes how an operation should be retried: the maximum number of
// attempts, the exponential backoff growth, the cap, and the jitter strategy.
//
// A Policy is safe for concurrent use once constructed. The embedded random
// source is guarded by the mutex inside *rand.Rand, however to keep jitter
// deterministic in tests callers may inject a seeded source.
type Policy struct {
	MaxAttempts       int
	InitialInterval   time.Duration
	MaxInterval       time.Duration
	Multiplier        float64
	RandomizationFact float64
	Jitter            JitterStrategy
	rng               *rand.Rand
}

// Option configures a Policy.
type Option func(*Policy)

// WithJitter sets the jitter strategy.
func WithJitter(j JitterStrategy) Option {
	return func(p *Policy) { p.Jitter = j }
}

// WithRandomizationFactor sets the randomization factor (0 <= f <= 1) used by
// decorrelated jitter. It defaults to 0.5.
func WithRandomizationFactor(f float64) Option {
	return func(p *Policy) { p.RandomizationFact = f }
}

// WithRNG injects a deterministic random source, primarily for testing.
func WithRNG(r *rand.Rand) Option {
	return func(p *Policy) { p.rng = r }
}

// NewPolicy constructs a Policy with sensible defaults and applies the given
// options. MaxAttempts is the total number of attempts (including the first),
// so a value of 3 means one initial try plus two retries.
func NewPolicy(maxAttempts int, initial, max time.Duration, opts ...Option) (*Policy, error) {
	if maxAttempts < 1 {
		return nil, fmt.Errorf("retry: max attempts must be >= 1, got %d", maxAttempts)
	}
	if initial <= 0 {
		return nil, fmt.Errorf("retry: initial interval must be positive, got %s", initial)
	}
	if max <= 0 {
		return nil, fmt.Errorf("retry: max interval must be positive, got %s", max)
	}
	if max < initial {
		return nil, fmt.Errorf("retry: max interval %s is smaller than initial %s", max, initial)
	}
	p := &Policy{
		MaxAttempts:       maxAttempts,
		InitialInterval:   initial,
		MaxInterval:       max,
		Multiplier:        2.0,
		RandomizationFact: 0.5,
		Jitter:            JitterFull,
		rng:               rand.New(rand.NewSource(time.Now().UnixNano())),
	}
	for _, opt := range opts {
		opt(p)
	}
	if p.Multiplier < 1.0 {
		p.Multiplier = 2.0
	}
	if p.RandomizationFact < 0 {
		p.RandomizationFact = 0
	}
	if p.RandomizationFact > 1 {
		p.RandomizationFact = 1
	}
	if p.rng == nil {
		p.rng = rand.New(rand.NewSource(time.Now().UnixNano()))
	}
	return p, nil
}

// MustNewPolicy is like NewPolicy but panics on error. Intended for package-level
// defaults in tests.
func MustNewPolicy(maxAttempts int, initial, max time.Duration, opts ...Option) *Policy {
	p, err := NewPolicy(maxAttempts, initial, max, opts...)
	if err != nil {
		panic(err)
	}
	return p
}

// ShouldContinue reports whether another attempt should be made given the number
// of attempts already performed (attempt starts at 1 for the first try).
func (p *Policy) ShouldContinue(attempt int) bool {
	return attempt < p.MaxAttempts
}

// AttemptsRemaining returns how many attempts are left, never negative.
func (p *Policy) AttemptsRemaining(attempt int) int {
	r := p.MaxAttempts - attempt
	if r < 0 {
		return 0
	}
	return r
}

// IsExhausted reports whether the policy has no retries left for the given
// attempt count.
func (p *Policy) IsExhausted(attempt int) bool {
	return attempt >= p.MaxAttempts
}

// BaseInterval computes the raw exponential backoff for the given attempt
// number (0-indexed: attempt 0 is the first retry) before jitter is applied.
// The result is capped at MaxInterval.
func (p *Policy) BaseInterval(attempt int) time.Duration {
	if attempt < 0 {
		attempt = 0
	}
	base := float64(p.InitialInterval)
	for i := 0; i < attempt; i++ {
		base *= p.Multiplier
		if base > float64(p.MaxInterval) {
			base = float64(p.MaxInterval)
			break
		}
	}
	if base > float64(p.MaxInterval) {
		base = float64(p.MaxInterval)
	}
	return time.Duration(base)
}

// NextBackoff returns the backoff duration to wait before the next attempt. The
// attempt parameter is the number of attempts already performed (0 before the
// first retry, 1 after the first failed retry, etc.). The value incorporates
// the configured jitter strategy.
func (p *Policy) NextBackoff(attempt int) time.Duration {
	base := p.BaseInterval(attempt)
	switch p.Jitter {
	case JitterNone:
		return base
	case JitterFull:
		return p.jitterFull(base)
	case JitterEqual:
		return p.jitterEqual(base)
	case JitterDecorrelated:
		return p.jitterDecorrelated(base)
	default:
		return base
	}
}

// jitterFull returns a uniform random value in [0, base].
func (p *Policy) jitterFull(base time.Duration) time.Duration {
	if base <= 0 {
		return 0
	}
	f := p.rng.Float64()
	return time.Duration(float64(base) * f)
}

// jitterEqual returns a uniform random value in [base/2, base].
func (p *Policy) jitterEqual(base time.Duration) time.Duration {
	if base <= 0 {
		return 0
	}
	half := float64(base) / 2.0
	f := p.rng.Float64()
	return time.Duration(half + half*f)
}

// jitterDecorrelated multiplies the base by (1 +/- randomizationFactor) using a
// decorrelated approach: temp = base * randomization, result in
// [base*(1-rf), base*(1+rf)] clamped to MaxInterval.
func (p *Policy) jitterDecorrelated(base time.Duration) time.Duration {
	if base <= 0 {
		return 0
	}
	rf := p.RandomizationFact
	delta := float64(base) * rf * p.rng.Float64()
	result := float64(base) - delta
	low := float64(base) * (1 - rf)
	if result < low {
		result = low
	}
	if result < 0 {
		result = 0
	}
	if result > float64(p.MaxInterval) {
		result = float64(p.MaxInterval)
	}
	return time.Duration(math.Round(result))
}

// Validate checks the policy is internally consistent.
func (p *Policy) Validate() error {
	if p.MaxAttempts < 1 {
		return fmt.Errorf("retry: max attempts must be >= 1")
	}
	if p.InitialInterval <= 0 {
		return fmt.Errorf("retry: initial interval must be positive")
	}
	if p.MaxInterval <= 0 {
		return fmt.Errorf("retry: max interval must be positive")
	}
	if p.MaxInterval < p.InitialInterval {
		return fmt.Errorf("retry: max interval smaller than initial")
	}
	return nil
}
