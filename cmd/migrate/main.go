package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"time"

	"skillflow/internal/config"
	"skillflow/internal/logging"
	"skillflow/internal/store/sqlite"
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
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	db, err := sqlite.Open(ctx, cfg.Storage.DBPath)
	if err != nil {
		logger.Fatal().Err(err).Msg("failed to open db")
	}
	defer db.Close()
	if err := db.Migrate(ctx); err != nil {
		logger.Fatal().Err(err).Msg("failed to migrate")
	}
	version, err := db.SchemaVersion(ctx)
	if err != nil {
		logger.Fatal().Err(err).Msg("failed to get schema version")
	}
	fmt.Fprintf(os.Stdout, "migrations applied, schema version: %d\n", version)
	logger.Info().Int("schema_version", version).Msg("migration complete")
}
