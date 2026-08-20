package worker

import (
	"context"
	"time"

	"skillflow/internal/logging"
	"skillflow/internal/service"
)

type ReclaimWorker struct {
	scheduleSvc *service.ScheduleService
	interval    time.Duration
	logger      *logging.Logger
}

func NewReclaimWorker(scheduleSvc *service.ScheduleService, interval time.Duration, logger *logging.Logger) *ReclaimWorker {
	return &ReclaimWorker{
		scheduleSvc: scheduleSvc,
		interval:    interval,
		logger:      logger,
	}
}

func (w *ReclaimWorker) Name() string { return "reclaim" }

func (w *ReclaimWorker) Interval() time.Duration { return w.interval }

func (w *ReclaimWorker) Tick(ctx context.Context) error {
	reclaimed, err := w.scheduleSvc.ReclaimExpired(ctx)
	if err != nil {
		return err
	}
	if len(reclaimed) > 0 {
		w.logger.Info().Int("reclaimed", len(reclaimed)).
			Msg("reclaimed expired operations")
	}
	return nil
}
