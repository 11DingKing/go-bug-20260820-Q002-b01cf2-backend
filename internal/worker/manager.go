package worker

import (
	"context"
	"sync"
	"time"

	"skillflow/internal/logging"
)

type Worker interface {
	Name() string
	Tick(ctx context.Context) error
	Interval() time.Duration
}

type Manager struct {
	workers  []Worker
	logger   *logging.Logger
	wg       sync.WaitGroup
	stopOnce sync.Once
	stopCh   chan struct{}
}

func NewManager(logger *logging.Logger) *Manager {
	return &Manager{
		logger: logger,
		stopCh: make(chan struct{}),
	}
}

func (m *Manager) Register(w Worker) {
	m.workers = append(m.workers, w)
}

func (m *Manager) Start(ctx context.Context) {
	for _, w := range m.workers {
		m.wg.Add(1)
		go m.runWorker(ctx, w)
	}
}

func (m *Manager) runWorker(ctx context.Context, w Worker) {
	defer m.wg.Done()
	ticker := time.NewTicker(w.Interval())
	defer ticker.Stop()
	m.logger.Info().Str("worker", w.Name()).Dur("interval", w.Interval()).
		Msg("worker started")
	for {
		select {
		case <-ctx.Done():
			m.logger.Info().Str("worker", w.Name()).Msg("worker stopped")
			return
		case <-m.stopCh:
			m.logger.Info().Str("worker", w.Name()).Msg("worker stopped via signal")
			return
		case <-ticker.C:
			if err := w.Tick(ctx); err != nil {
				m.logger.Error().Str("worker", w.Name()).Err(err).
					Msg("worker tick failed")
			}
		}
	}
}

func (m *Manager) Stop(ctx context.Context) error {
	m.stopOnce.Do(func() {
		close(m.stopCh)
	})
	done := make(chan struct{})
	go func() {
		m.wg.Wait()
		close(done)
	}()
	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (m *Manager) WorkerCount() int {
	return len(m.workers)
}
