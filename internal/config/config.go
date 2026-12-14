package config

import (
	"cmp"
	"errors"
	"os"
	"strings"
	"time"
)

const (
	envAdminToken            = "ADMIN_TOKEN"
	envDatabaseURL           = "DATABASE_URL"
	envEncryptionKey         = "ENCRYPTION_KEY"
	envPreviousEncryptionKey = "ENCRYPTION_KEY_PREVIOUS"
	envTelemetry             = "TELEMETRY_ENDPOINT"
	envEnvironment           = "TELEMETRY_ENVIRONMENT"
	envVersion               = "VERSION"

	Addr             = ":8080"
	ReadTimeout      = 30 * time.Second
	WriteTimeout     = 30 * time.Second
	IdleTimeout      = 120 * time.Second
	ShutdownTimeout  = 30 * time.Second
	ReadBufferSize   = 4 << 10
	WriteBufferSize  = 1 << 10
	MaxDBConns       = 4
	EventRetention   = 90 * 24 * time.Hour
	PrunePeriod      = 24 * time.Hour
	WritebackPeriod  = time.Second
	BalancePeriod    = 15 * time.Minute
	BalanceTimeout   = 15 * time.Second
	AuthCacheTTL     = time.Minute
	MigrationTimeout = 5 * time.Second
	MigrationsDir    = "./migrations"
)

const (
	defaultEnvironment = "local"
	unknownRevision    = "unknown"
	telemetrySample    = 1.0
	telemetryFlush     = 5 * time.Second
)

var postgresSchemes = []string{"postgres://", "postgresql://"}

var (
	ErrNoAdminToken = errors.New(envAdminToken + " is required - generate with: openssl rand -hex 32")
	ErrDatabaseURL  = errors.New(envDatabaseURL + " must be a postgres:// URL")
)

type Config struct {
	DatabaseURL           string
	EncryptionKey         string
	PreviousEncryptionKey string
	AdminToken            string
	Telemetry             Telemetry
}

type Telemetry struct {
	Endpoint     string
	Environment  string
	Revision     string
	SampleRatio  float64
	FlushTimeout time.Duration
}

func Load() (*Config, error) {
	cfg := &Config{
		DatabaseURL:           os.Getenv(envDatabaseURL),
		EncryptionKey:         os.Getenv(envEncryptionKey),
		PreviousEncryptionKey: os.Getenv(envPreviousEncryptionKey),
		AdminToken:            os.Getenv(envAdminToken),
		Telemetry: Telemetry{
			Endpoint:     os.Getenv(envTelemetry),
			Environment:  cmp.Or(os.Getenv(envEnvironment), defaultEnvironment),
			Revision:     cmp.Or(os.Getenv(envVersion), unknownRevision),
			SampleRatio:  telemetrySample,
			FlushTimeout: telemetryFlush,
		},
	}
	if cfg.AdminToken == "" {
		return nil, ErrNoAdminToken
	}
	if !hasAnyPrefix(cfg.DatabaseURL, postgresSchemes) {
		return nil, ErrDatabaseURL
	}
	return cfg, nil
}

func hasAnyPrefix(s string, prefixes []string) bool {
	for _, p := range prefixes {
		if strings.HasPrefix(s, p) {
			return true
		}
	}
	return false
}
