package config

import (
	"fmt"
	"os"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

type Config struct {
	Server    ServerConfig    `yaml:"server"`
	Storage   StorageConfig   `yaml:"storage"`
	Scheduler SchedulerConfig `yaml:"scheduler"`
	Executor  ExecutorConfig  `yaml:"executor"`
	Callback  CallbackConfig  `yaml:"callback"`
	Capacity  CapacityConfig  `yaml:"capacity"`
	Logging   LoggingConfig   `yaml:"logging"`
}

type ServerConfig struct {
	Port            int           `yaml:"port"`
	ReadTimeout     time.Duration `yaml:"read_timeout"`
	WriteTimeout    time.Duration `yaml:"write_timeout"`
	ShutdownTimeout time.Duration `yaml:"shutdown_timeout"`
}

type StorageConfig struct {
	DataDir  string `yaml:"data_dir"`
	DBPath   string `yaml:"db_path"`
	ShardDir string `yaml:"shard_dir"`
}

type SchedulerConfig struct {
	ClaimTimeout        time.Duration `yaml:"claim_timeout"`
	ReclaimInterval     time.Duration `yaml:"reclaim_interval"`
	MaxRetries          int           `yaml:"max_retries"`
	OperationBackoff    time.Duration `yaml:"operation_backoff"`
	OperationBackoffMax time.Duration `yaml:"operation_backoff_max"`
	BackoffJitter       string        `yaml:"backoff_jitter"`
}

type ExecutorConfig struct {
	PollInterval  time.Duration `yaml:"poll_interval"`
	MaxConcurrent int           `yaml:"max_concurrent"`
}

type CallbackConfig struct {
	Secret            string        `yaml:"secret"`
	MaxRetries        int           `yaml:"max_retries"`
	InitialBackoff    time.Duration `yaml:"initial_backoff"`
	MaxBackoff        time.Duration `yaml:"max_backoff"`
	BackoffJitter     string        `yaml:"backoff_jitter"`
	BackoffMultiplier float64       `yaml:"backoff_multiplier"`
}

type CapacityConfig struct {
	DailyLimit int `yaml:"daily_limit"`
	MaxQueue   int `yaml:"max_queue"`
}

type LoggingConfig struct {
	Level  string `yaml:"level"`
	Format string `yaml:"format"`
}

func Default() *Config {
	return &Config{
		Server: ServerConfig{
			Port:            55035,
			ReadTimeout:     30 * time.Second,
			WriteTimeout:    30 * time.Second,
			ShutdownTimeout: 15 * time.Second,
		},
		Storage: StorageConfig{
			DataDir:  "./data",
			DBPath:   "./data/skillflow.db",
			ShardDir: "./data/shards",
		},
		Scheduler: SchedulerConfig{
			ClaimTimeout:        5 * time.Minute,
			ReclaimInterval:     30 * time.Second,
			MaxRetries:          3,
			OperationBackoff:    2 * time.Second,
			OperationBackoffMax: 30 * time.Second,
			BackoffJitter:       "full",
		},
		Executor: ExecutorConfig{
			PollInterval:  5 * time.Second,
			MaxConcurrent: 4,
		},
		Callback: CallbackConfig{
			Secret:            "change-me-in-production",
			MaxRetries:        5,
			InitialBackoff:    1 * time.Second,
			MaxBackoff:        60 * time.Second,
			BackoffJitter:     "full",
			BackoffMultiplier: 2.0,
		},
		Capacity: CapacityConfig{
			DailyLimit: 1000,
			MaxQueue:   500,
		},
		Logging: LoggingConfig{
			Level:  "info",
			Format: "json",
		},
	}
}

func Load(path string) (*Config, error) {
	cfg := Default()
	if path != "" {
		data, err := os.ReadFile(path)
		if err != nil {
			return nil, fmt.Errorf("read config file %s: %w", path, err)
		}
		if err := yaml.Unmarshal(data, cfg); err != nil {
			return nil, fmt.Errorf("parse config yaml: %w", err)
		}
	}
	applyEnvOverrides(cfg)
	if err := cfg.Validate(); err != nil {
		return nil, fmt.Errorf("config validation: %w", err)
	}
	return cfg, nil
}

func (c *Config) Validate() error {
	if err := c.Server.Validate(); err != nil {
		return err
	}
	if err := c.Storage.Validate(); err != nil {
		return err
	}
	if err := c.Scheduler.Validate(); err != nil {
		return err
	}
	if err := c.Executor.Validate(); err != nil {
		return err
	}
	if err := c.Callback.Validate(); err != nil {
		return err
	}
	if err := c.Capacity.Validate(); err != nil {
		return err
	}
	if err := c.Logging.Validate(); err != nil {
		return err
	}
	return nil
}

func (c *ServerConfig) Validate() error {
	if c.Port <= 0 || c.Port > 65535 {
		return fmt.Errorf("server.port must be 1-65535, got %d", c.Port)
	}
	if c.ReadTimeout <= 0 {
		return fmt.Errorf("server.read_timeout must be positive")
	}
	if c.WriteTimeout <= 0 {
		return fmt.Errorf("server.write_timeout must be positive")
	}
	if c.ShutdownTimeout <= 0 {
		return fmt.Errorf("server.shutdown_timeout must be positive")
	}
	return nil
}

func (c *StorageConfig) Validate() error {
	if c.DataDir == "" {
		return fmt.Errorf("storage.data_dir must not be empty")
	}
	if c.DBPath == "" {
		return fmt.Errorf("storage.db_path must not be empty")
	}
	if c.ShardDir == "" {
		return fmt.Errorf("storage.shard_dir must not be empty")
	}
	return nil
}

func (c *SchedulerConfig) Validate() error {
	if c.ClaimTimeout <= 0 {
		return fmt.Errorf("scheduler.claim_timeout must be positive")
	}
	if c.ReclaimInterval <= 0 {
		return fmt.Errorf("scheduler.reclaim_interval must be positive")
	}
	if c.MaxRetries <= 0 {
		return fmt.Errorf("scheduler.max_retries must be positive")
	}
	if c.OperationBackoff < 0 {
		return fmt.Errorf("scheduler.operation_backoff must be non-negative")
	}
	if c.OperationBackoffMax < 0 {
		return fmt.Errorf("scheduler.operation_backoff_max must be non-negative")
	}
	if c.OperationBackoff > 0 && c.OperationBackoffMax > 0 && c.OperationBackoffMax < c.OperationBackoff {
		return fmt.Errorf("scheduler.operation_backoff_max must be >= operation_backoff")
	}
	return nil
}

func (c *ExecutorConfig) Validate() error {
	if c.PollInterval <= 0 {
		return fmt.Errorf("executor.poll_interval must be positive")
	}
	if c.MaxConcurrent <= 0 {
		return fmt.Errorf("executor.max_concurrent must be positive")
	}
	return nil
}

func (c *CallbackConfig) Validate() error {
	if c.Secret == "" {
		return fmt.Errorf("callback.secret must not be empty")
	}
	if c.MaxRetries <= 0 {
		return fmt.Errorf("callback.max_retries must be positive")
	}
	if c.InitialBackoff <= 0 {
		return fmt.Errorf("callback.initial_backoff must be positive")
	}
	if c.MaxBackoff <= 0 {
		return fmt.Errorf("callback.max_backoff must be positive")
	}
	if c.BackoffJitter != "" && c.BackoffJitter != "none" && c.BackoffJitter != "full" &&
		c.BackoffJitter != "equal" && c.BackoffJitter != "decorrelated" {
		return fmt.Errorf("callback.backoff_jitter must be none, full, equal or decorrelated, got %q", c.BackoffJitter)
	}
	if c.BackoffMultiplier < 1.0 {
		return fmt.Errorf("callback.backoff_multiplier must be >= 1.0, got %f", c.BackoffMultiplier)
	}
	return nil
}

func (c *CapacityConfig) Validate() error {
	if c.DailyLimit <= 0 {
		return fmt.Errorf("capacity.daily_limit must be positive")
	}
	if c.MaxQueue <= 0 {
		return fmt.Errorf("capacity.max_queue must be positive")
	}
	return nil
}

func (c *LoggingConfig) Validate() error {
	switch strings.ToLower(c.Level) {
	case "debug", "info", "warn", "error", "fatal":
		return nil
	default:
		return fmt.Errorf("logging.level %q is not a valid level", c.Level)
	}
}

func (c *LoggingConfig) LevelLower() string { return strings.ToLower(c.Level) }
