package config

import (
	"os"
	"strconv"
	"strings"
	"time"
)

func applyEnvOverrides(c *Config) {
	if v := os.Getenv("SKILLFLOW_SERVER_PORT"); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			c.Server.Port = n
		}
	}
	if v := os.Getenv("SKILLFLOW_SERVER_READ_TIMEOUT"); v != "" {
		if d, err := time.ParseDuration(v); err == nil {
			c.Server.ReadTimeout = d
		}
	}
	if v := os.Getenv("SKILLFLOW_SERVER_WRITE_TIMEOUT"); v != "" {
		if d, err := time.ParseDuration(v); err == nil {
			c.Server.WriteTimeout = d
		}
	}
	if v := os.Getenv("SKILLFLOW_SERVER_SHUTDOWN_TIMEOUT"); v != "" {
		if d, err := time.ParseDuration(v); err == nil {
			c.Server.ShutdownTimeout = d
		}
	}
	if v := os.Getenv("SKILLFLOW_STORAGE_DATA_DIR"); v != "" {
		c.Storage.DataDir = v
	}
	if v := os.Getenv("SKILLFLOW_STORAGE_DB_PATH"); v != "" {
		c.Storage.DBPath = v
	}
	if v := os.Getenv("SKILLFLOW_STORAGE_SHARD_DIR"); v != "" {
		c.Storage.ShardDir = v
	}
	if v := os.Getenv("SKILLFLOW_SCHEDULER_CLAIM_TIMEOUT"); v != "" {
		if d, err := time.ParseDuration(v); err == nil {
			c.Scheduler.ClaimTimeout = d
		}
	}
	if v := os.Getenv("SKILLFLOW_SCHEDULER_RECLAIM_INTERVAL"); v != "" {
		if d, err := time.ParseDuration(v); err == nil {
			c.Scheduler.ReclaimInterval = d
		}
	}
	if v := os.Getenv("SKILLFLOW_SCHEDULER_MAX_RETRIES"); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			c.Scheduler.MaxRetries = n
		}
	}
	if v := os.Getenv("SKILLFLOW_SCHEDULER_OPERATION_BACKOFF"); v != "" {
		if d, err := time.ParseDuration(v); err == nil {
			c.Scheduler.OperationBackoff = d
		}
	}
	if v := os.Getenv("SKILLFLOW_SCHEDULER_OPERATION_BACKOFF_MAX"); v != "" {
		if d, err := time.ParseDuration(v); err == nil {
			c.Scheduler.OperationBackoffMax = d
		}
	}
	if v := os.Getenv("SKILLFLOW_SCHEDULER_BACKOFF_JITTER"); v != "" {
		c.Scheduler.BackoffJitter = v
	}
	if v := os.Getenv("SKILLFLOW_EXECUTOR_POLL_INTERVAL"); v != "" {
		if d, err := time.ParseDuration(v); err == nil {
			c.Executor.PollInterval = d
		}
	}
	if v := os.Getenv("SKILLFLOW_EXECUTOR_MAX_CONCURRENT"); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			c.Executor.MaxConcurrent = n
		}
	}
	if v := os.Getenv("SKILLFLOW_CALLBACK_SECRET"); v != "" {
		c.Callback.Secret = v
	}
	if v := os.Getenv("SKILLFLOW_CALLBACK_MAX_RETRIES"); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			c.Callback.MaxRetries = n
		}
	}
	if v := os.Getenv("SKILLFLOW_CALLBACK_INITIAL_BACKOFF"); v != "" {
		if d, err := time.ParseDuration(v); err == nil {
			c.Callback.InitialBackoff = d
		}
	}
	if v := os.Getenv("SKILLFLOW_CALLBACK_MAX_BACKOFF"); v != "" {
		if d, err := time.ParseDuration(v); err == nil {
			c.Callback.MaxBackoff = d
		}
	}
	if v := os.Getenv("SKILLFLOW_CALLBACK_BACKOFF_JITTER"); v != "" {
		c.Callback.BackoffJitter = v
	}
	if v := os.Getenv("SKILLFLOW_CALLBACK_BACKOFF_MULTIPLIER"); v != "" {
		if f, err := strconv.ParseFloat(v, 64); err == nil {
			c.Callback.BackoffMultiplier = f
		}
	}
	if v := os.Getenv("SKILLFLOW_CAPACITY_DAILY_LIMIT"); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			c.Capacity.DailyLimit = n
		}
	}
	if v := os.Getenv("SKILLFLOW_CAPACITY_MAX_QUEUE"); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			c.Capacity.MaxQueue = n
		}
	}
	if v := os.Getenv("SKILLFLOW_LOGGING_LEVEL"); v != "" {
		c.Logging.Level = strings.ToLower(v)
	}
	if v := os.Getenv("SKILLFLOW_LOGGING_FORMAT"); v != "" {
		c.Logging.Format = v
	}
}
