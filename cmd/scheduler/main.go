package main

import (
	"context"
	"flag"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"skillflow/internal/app"
	"skillflow/internal/config"
	"skillflow/internal/domain"
	"skillflow/internal/logging"
	"skillflow/internal/worker"
)

func main() {
	configPath := flag.String("config", "config/config.yaml", "path to config file")
	controlPort := flag.Int("control-port", 55036, "control port")
	flag.Parse()
	logger := logging.New("info", "json", os.Stderr)
	cfg, err := config.Load(*configPath)
	if err != nil {
		logger.Fatal().Err(err).Msg("failed to load config")
	}
	logger = logging.New(cfg.Logging.Level, cfg.Logging.Format, os.Stderr)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	container, err := app.NewContainer(ctx, cfg, logger, domain.SystemClock{})
	if err != nil {
		logger.Fatal().Err(err).Msg("failed to create container")
	}
	defer container.Close()
	if _, err := container.ResumeSvc.Recover(ctx); err != nil {
		logger.Error().Err(err).Msg("resume recovery failed")
	}
	mgr := worker.NewManager(logger.WithComponent("scheduler-worker"))
	mgr.Register(worker.NewSchedulerWorker(container.ScheduleSvc, container.RescheduleSvc, container.CapacitySvc, 10*time.Second, logger))
	mgr.Register(worker.NewReclaimWorker(container.ScheduleSvc, cfg.Scheduler.ReclaimInterval, logger))
	mgr.Start(ctx)
	mux := http.NewServeMux()
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"status":"ok","component":"scheduler"}`))
	})
	mux.HandleFunc("/readyz", func(w http.ResponseWriter, r *http.Request) {
		if err := container.DB.PingContext(r.Context()); err != nil {
			w.WriteHeader(http.StatusServiceUnavailable)
			w.Write([]byte(`{"status":"not_ready"}`))
			return
		}
		w.Write([]byte(`{"status":"ready"}`))
	})
	mux.HandleFunc("/stats", func(w http.ResponseWriter, r *http.Request) {
		stats, err := container.StatsSvc.GetStats(r.Context())
		if err != nil {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		fmt.Fprintf(w, `{"cohort_counts":%d,"operation_counts":%d}`, len(stats.CohortCounts), len(stats.OperationCounts))
	})
	controlSrv := &http.Server{
		Addr:    fmt.Sprintf(":%d", *controlPort),
		Handler: mux,
	}
	go func() {
		logger.Info().Int("port", *controlPort).Msg("scheduler control server starting")
		if err := controlSrv.ListenAndServe(); err != nil {
			logger.Error().Err(err).Msg("control server error")
		}
	}()
	logger.Info().Msg("skillflow scheduler started")
	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
	<-sigCh
	logger.Info().Msg("scheduler shutting down")
	shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), cfg.Server.ShutdownTimeout)
	defer shutdownCancel()
	_ = mgr.Stop(shutdownCtx)
	_ = controlSrv.Shutdown(shutdownCtx)
	logger.Info().Msg("scheduler stopped")
}
