package main

import (
	"context"
	"flag"
	"os"
	"os/signal"
	"syscall"
	"time"

	"skillflow/internal/app"
	"skillflow/internal/config"
	"skillflow/internal/domain"
	"skillflow/internal/logging"
	httptransport "skillflow/internal/transport/http"
	"skillflow/internal/worker"
)

func main() {
	configPath := flag.String("config", "config/config.yaml", "path to config file")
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
	mgr := worker.NewManager(logger.WithComponent("worker"))
	mgr.Register(worker.NewReclaimWorker(container.ScheduleSvc, cfg.Scheduler.ReclaimInterval, logger))
	mgr.Register(worker.NewCallbackRetryWorker(container.CallbackSvc, container.FailureSvc, 30*time.Second, logger))
	mgr.Register(worker.NewSchedulerWorker(container.ScheduleSvc, container.RescheduleSvc, container.CapacitySvc, 10*time.Second, logger))
	mgr.Start(ctx)
	deps := &httptransport.Dependencies{
		IngestSvc:        container.IngestSvc,
		ScheduleSvc:      container.ScheduleSvc,
		ExecuteSvc:       container.ExecuteSvc,
		RescheduleSvc:    container.RescheduleSvc,
		CapacitySvc:      container.CapacitySvc,
		CallbackSvc:      container.CallbackSvc,
		QualificationSvc: container.QualificationSvc,
		IncidentSvc:      container.IncidentSvc,
		FailureSvc:       container.FailureSvc,
		DeadLetterSvc:    container.DeadLetterSvc,
		StatsSvc:         container.StatsSvc,
		ResumeSvc:        container.ResumeSvc,
		ShardRecovery:    container.ShardRecovery,
		CohortRepo:       container.CohortRepo,
		DB:               container.DB,
		Logger:           logger,
		DataDir:          cfg.Storage.DataDir,
		ShardDir:         cfg.Storage.ShardDir,
		ReadyChecker:     container.ReadyChecker(),
		AuditSvc:         container.AuditSvc,
		ResourceSvc:      container.ResourceSvc,
	}
	srv := httptransport.NewServer(cfg, deps, logger)
	go func() {
		if err := srv.ListenAndServe(); err != nil {
			logger.Error().Err(err).Msg("http server error")
		}
	}()
	logger.Info().Int("port", cfg.Server.Port).Msg("skillflow server started")
	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
	sig := <-sigCh
	logger.Info().Str("signal", sig.String()).Msg("received signal, shutting down")
	shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), cfg.Server.ShutdownTimeout)
	defer shutdownCancel()
	_ = mgr.Stop(shutdownCtx)
	_ = srv.Shutdown(shutdownCtx)
	logger.Info().Msg("server stopped")
}
