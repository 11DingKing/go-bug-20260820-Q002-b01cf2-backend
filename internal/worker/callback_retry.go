package worker

import (
	"context"
	"time"

	"skillflow/internal/logging"
	"skillflow/internal/service"
)

type CallbackRetryWorker struct {
	callbackSvc *service.CallbackService
	failureSvc  *service.FailureService
	interval    time.Duration
	logger      *logging.Logger
}

func NewCallbackRetryWorker(
	callbackSvc *service.CallbackService,
	failureSvc *service.FailureService,
	interval time.Duration,
	logger *logging.Logger,
) *CallbackRetryWorker {
	return &CallbackRetryWorker{
		callbackSvc: callbackSvc,
		failureSvc:  failureSvc,
		interval:    interval,
		logger:      logger,
	}
}

func (w *CallbackRetryWorker) Name() string { return "callback_retry" }

func (w *CallbackRetryWorker) Interval() time.Duration { return w.interval }

func (w *CallbackRetryWorker) Tick(ctx context.Context) error {
	sent, failed, err := w.callbackSvc.DispatchPending(ctx)
	if err != nil {
		return err
	}
	if sent > 0 || failed > 0 {
		w.logger.Info().
			Int("sent", sent).
			Int("failed", failed).
			Msg("callback dispatch cycle")
	}
	return nil
}
