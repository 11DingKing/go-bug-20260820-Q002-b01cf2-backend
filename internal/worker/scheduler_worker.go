package worker

import (
	"context"
	"time"

	"skillflow/internal/logging"
	"skillflow/internal/service"
)

type SchedulerWorker struct {
	scheduleSvc   *service.ScheduleService
	rescheduleSvc *service.RescheduleService
	capacitySvc   *service.CapacityService
	interval      time.Duration
	logger        *logging.Logger
}

func NewSchedulerWorker(
	scheduleSvc *service.ScheduleService,
	rescheduleSvc *service.RescheduleService,
	capacitySvc *service.CapacityService,
	interval time.Duration,
	logger *logging.Logger,
) *SchedulerWorker {
	return &SchedulerWorker{
		scheduleSvc:   scheduleSvc,
		rescheduleSvc: rescheduleSvc,
		capacitySvc:   capacitySvc,
		interval:      interval,
		logger:        logger,
	}
}

func (w *SchedulerWorker) Name() string { return "scheduler" }

func (w *SchedulerWorker) Interval() time.Duration { return w.interval }

func (w *SchedulerWorker) Tick(ctx context.Context) error {
	created, err := w.scheduleSvc.SchedulePending(ctx)
	if err != nil {
		return err
	}
	if created > 0 {
		w.logger.Info().Int("created", created).Msg("scheduled pending cohorts")
	}
	admitted, err := w.capacitySvc.ProcessQueue(ctx)
	if err != nil {
		w.logger.Error().Err(err).Msg("capacity queue processing failed")
	} else if admitted > 0 {
		w.logger.Info().Int("admitted", admitted).Msg("admitted queued cohorts")
	}
	result, err := w.rescheduleSvc.RescheduleAndEnter(ctx)
	if err != nil {
		return err
	}
	if result.EnteredCount > 0 || result.LateCount > 0 {
		w.logger.Info().
			Int("entered", result.EnteredCount).
			Int("late", result.LateCount).
			Int("skipped", result.SkippedCount).
			Msg("reschedule and enter cycle")
	}
	return nil
}
