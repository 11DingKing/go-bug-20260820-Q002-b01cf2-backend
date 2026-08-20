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
)

func main() {
	configPath := flag.String("config", "config/config.yaml", "path to config file")
	executorID := flag.String("id", "executor-1", "executor identifier")
	controlPort := flag.Int("control-port", 55037, "control port")
	pollInterval := flag.Duration("poll", 5*time.Second, "poll interval")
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
	mux := http.NewServeMux()
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"status":"ok","component":"executor"}`))
	})
	mux.HandleFunc("/readyz", func(w http.ResponseWriter, r *http.Request) {
		if err := container.DB.PingContext(r.Context()); err != nil {
			w.WriteHeader(http.StatusServiceUnavailable)
			w.Write([]byte(`{"status":"not_ready"}`))
			return
		}
		w.Write([]byte(`{"status":"ready"}`))
	})
	controlSrv := &http.Server{
		Addr:    fmt.Sprintf(":%d", *controlPort),
		Handler: mux,
	}
	go func() {
		logger.Info().Int("port", *controlPort).Msg("executor control server starting")
		if err := controlSrv.ListenAndServe(); err != nil {
			logger.Error().Err(err).Msg("control server error")
		}
	}()
	go func() {
		ticker := time.NewTicker(*pollInterval)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				result, err := container.ExecuteSvc.ClaimAndProcess(ctx, *executorID)
				if err != nil {
					logger.Error().Err(err).Msg("executor claim and process failed")
					continue
				}
				if result != nil {
					logger.Info().
						Str("operation_id", result.OperationID).
						Str("cohort_id", result.CohortID).
						Int("valid_docs", result.ValidDocs).
						Int("isolated", result.Isolated).
						Msg("operation processed")
				}
			}
		}
	}()
	logger.Info().Str("executor_id", *executorID).Msg("skillflow executor started")
	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
	<-sigCh
	logger.Info().Msg("executor shutting down")
	shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), cfg.Server.ShutdownTimeout)
	defer shutdownCancel()
	_ = controlSrv.Shutdown(shutdownCtx)
	logger.Info().Msg("executor stopped")
}
