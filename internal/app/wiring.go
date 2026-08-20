package app

import (
	"context"

	"skillflow/internal/config"
	"skillflow/internal/deadletter"
	"skillflow/internal/retry"
	"skillflow/internal/service"
)

// buildCallbackRetryPolicy translates the callback configuration into a retry
// Policy with exponential backoff and the configured jitter strategy.
func buildCallbackRetryPolicy(cfg *config.Config) *retry.Policy {
	jitter := retry.JitterFull
	switch cfg.Callback.BackoffJitter {
	case "none":
		jitter = retry.JitterNone
	case "equal":
		jitter = retry.JitterEqual
	case "decorrelated":
		jitter = retry.JitterDecorrelated
	case "":
		jitter = retry.JitterFull
	}
	p, err := retry.NewPolicy(
		cfg.Callback.MaxRetries+1,
		cfg.Callback.InitialBackoff,
		cfg.Callback.MaxBackoff,
		retry.WithJitter(jitter),
	)
	if err != nil {
		return retry.MustNewPolicy(
			cfg.Callback.MaxRetries+1,
			cfg.Callback.InitialBackoff,
			cfg.Callback.MaxBackoff,
			retry.WithJitter(jitter),
		)
	}
	if cfg.Callback.BackoffMultiplier >= 1.0 {
		p.Multiplier = cfg.Callback.BackoffMultiplier
	}
	return p
}

// buildSchedulerRetryPolicy builds a retry policy for operation reclaim backoff
// from the scheduler configuration.
func buildSchedulerRetryPolicy(cfg *config.Config) *retry.Policy {
	if cfg.Scheduler.OperationBackoff <= 0 {
		return nil
	}
	maxBackoff := cfg.Scheduler.OperationBackoffMax
	if maxBackoff <= 0 {
		maxBackoff = cfg.Scheduler.OperationBackoff * 10
	}
	jitter := retry.JitterFull
	switch cfg.Scheduler.BackoffJitter {
	case "none":
		jitter = retry.JitterNone
	case "equal":
		jitter = retry.JitterEqual
	case "decorrelated":
		jitter = retry.JitterDecorrelated
	}
	p, err := retry.NewPolicy(
		cfg.Scheduler.MaxRetries+1,
		cfg.Scheduler.OperationBackoff,
		maxBackoff,
		retry.WithJitter(jitter),
	)
	if err != nil {
		return nil
	}
	return p
}

// burierAdapter bridges the deadletter.Service to the service.DeadLetterBurier
// interface used by the callback and schedule services.
type burierAdapter struct {
	svc *deadletter.Service
}

func (a *burierAdapter) Bury(ctx context.Context, entityType, entityID, lastError string, attempts int) error {
	_, err := a.svc.Bury(ctx, deadletter.BuryRequest{
		EntityType: deadletter.EntityType(entityType),
		EntityID:   entityID,
		LastError:  lastError,
		Attempts:   attempts,
	})
	return err
}

// deadLetterIDGen adapts service.IDGen to the deadletter.IDGenerator interface.
type deadLetterIDGen struct {
	idGen *service.IDGen
}

func (g *deadLetterIDGen) NewID() string {
	return g.idGen.FailureID()
}
