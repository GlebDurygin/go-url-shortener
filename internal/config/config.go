package config

import (
	"crypto/rand"
	"flag"
	"fmt"
	"os"
	"time"
)

type Config struct {
	ServerAddress       string
	BaseURL             string
	FileStoragePath     string
	DatabaseDSN         string
	AuthSecret          string
	WorkerQueueSize     int
	WorkerBatchSize     int
	WorkerFlushInterval time.Duration
}

func Parse(args []string) (Config, error) {
	var config Config

	flags := flag.NewFlagSet("shortener", flag.ContinueOnError)
	flags.StringVar(&config.ServerAddress, "a", ":8080", "Server HTTP address")
	flags.StringVar(&config.BaseURL, "b", "http://localhost:8080", "Base URL for shortened URLs")
	flags.StringVar(&config.FileStoragePath, "f", "", "Path to JSON URL storage")
	flags.StringVar(&config.DatabaseDSN, "d", "", "PostgreSQL connection string")
	flags.StringVar(&config.AuthSecret, "s", rand.Text(), "Authentication secret")
	flags.IntVar(&config.WorkerQueueSize, "wqs", 1024, "Buffered worker requests")
	flags.IntVar(&config.WorkerBatchSize, "wbs", 100, "Maximum items per worker batch")
	flags.DurationVar(&config.WorkerFlushInterval, "wfi", time.Second, "Worker flush interval")

	if err := flags.Parse(args); err != nil {
		return Config{}, err
	}

	if err := parseEnvs(flags); err != nil {
		return Config{}, err
	}
	return config, nil
}

func parseEnvs(flags *flag.FlagSet) error {
	for env, name := range map[string]string{
		"SERVER_ADDRESS":        "a",
		"BASE_URL":              "b",
		"FILE_STORAGE_PATH":     "f",
		"DATABASE_DSN":          "d",
		"AUTH_SECRET":           "s",
		"WORKER_QUEUE_SIZE":     "wqs",
		"WORKER_BATCH_SIZE":     "wbs",
		"WORKER_FLUSH_INTERVAL": "wfi",
	} {
		if value := os.Getenv(env); value != "" {
			if err := flags.Set(name, value); err != nil {
				return fmt.Errorf("parse %s: %w", env, err)
			}
		}
	}
	return nil
}
