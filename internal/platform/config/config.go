package config

import (
	"bufio"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

// Config is the process-wide configuration loaded from environment.
type Config struct {
	Env           string
	HTTPAddr      string
	LogLevel      string
	DatabaseURL   string
	JWTSecret     string
	Store         string // memory | postgres
	MigrationsDir string
	AutoMigrate   bool
	MetricsAddr   string // optional /metrics listen addr for ingest/worker
	Traccar       TraccarConfig
	EventBus      EventBusConfig
	OIDC          OIDCConfig
	OverspeedKmh  float64
	ShutdownGrace time.Duration
}

type TraccarConfig struct {
	BaseURL       string
	APIToken      string
	WebhookSecret string
	Enabled       bool
}

type EventBusConfig struct {
	Driver   string // memory | kafka
	Brokers  []string
	Topic    string
	DLQTopic string
}

type OIDCConfig struct {
	Issuer   string
	Audience string
}

func Load() (Config, error) {
	_ = loadDotEnv(".env")

	cfg := Config{
		Env:           getenv("OSTOUL_ENV", "development"),
		HTTPAddr:      getenv("OSTOUL_HTTP_ADDR", ":8080"),
		LogLevel:      getenv("OSTOUL_LOG_LEVEL", "info"),
		DatabaseURL:   os.Getenv("OSTOUL_DATABASE_URL"),
		JWTSecret:     getenv("OSTOUL_JWT_SECRET", "dev-only-change-me"),
		Store:         getenv("OSTOUL_STORE", "postgres"),
		MigrationsDir: getenv("OSTOUL_MIGRATIONS_DIR", "migrations"),
		AutoMigrate:   boolEnv("OSTOUL_AUTO_MIGRATE", true),
		MetricsAddr:   getenv("OSTOUL_METRICS_ADDR", ""),
		ShutdownGrace: durationEnv("OSTOUL_SHUTDOWN_GRACE", 15*time.Second),
		OverspeedKmh:  floatEnv("OSTOUL_OVERSPEED_KMH", 120),
		Traccar: TraccarConfig{
			BaseURL:       getenv("OSTOUL_TRACCAR_BASE_URL", "http://localhost:8082"),
			APIToken:      os.Getenv("OSTOUL_TRACCAR_API_TOKEN"),
			WebhookSecret: os.Getenv("OSTOUL_TRACCAR_WEBHOOK_SECRET"),
			Enabled:       boolEnv("OSTOUL_TRACCAR_ENABLED", false),
		},
		EventBus: EventBusConfig{
			Driver:   getenv("OSTOUL_EVENTBUS_DRIVER", "memory"),
			Brokers:  splitCSV(getenv("OSTOUL_KAFKA_BROKERS", "localhost:9092")),
			Topic:    getenv("OSTOUL_KAFKA_TOPIC", "ostoul.events"),
			DLQTopic: getenv("OSTOUL_KAFKA_DLQ_TOPIC", "ostoul.events.dlq"),
		},
		OIDC: OIDCConfig{
			Issuer:   os.Getenv("OSTOUL_OIDC_ISSUER"),
			Audience: os.Getenv("OSTOUL_OIDC_AUDIENCE"),
		},
	}

	if cfg.Env == "production" && cfg.JWTSecret == "dev-only-change-me" {
		return Config{}, fmt.Errorf("OSTOUL_JWT_SECRET must be set in production")
	}
	if cfg.Store == "postgres" && cfg.DatabaseURL == "" {
		return Config{}, fmt.Errorf("OSTOUL_DATABASE_URL is required when OSTOUL_STORE=postgres")
	}
	return cfg, nil
}

// loadDotEnv loads KEY=VALUE pairs from path into the process environment.
// Existing env vars are not overwritten. Missing file is ignored.
func loadDotEnv(path string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()

	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		key, val, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		key = strings.TrimSpace(key)
		val = strings.TrimSpace(val)
		if len(val) >= 2 {
			if (val[0] == '"' && val[len(val)-1] == '"') || (val[0] == '\'' && val[len(val)-1] == '\'') {
				val = val[1 : len(val)-1]
			}
		}
		if key == "" {
			continue
		}
		if _, exists := os.LookupEnv(key); exists {
			continue
		}
		_ = os.Setenv(key, val)
	}
	return sc.Err()
}

func getenv(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}

func boolEnv(key string, fallback bool) bool {
	v := strings.TrimSpace(os.Getenv(key))
	if v == "" {
		return fallback
	}
	b, err := strconv.ParseBool(v)
	if err != nil {
		return fallback
	}
	return b
}

func durationEnv(key string, fallback time.Duration) time.Duration {
	v := strings.TrimSpace(os.Getenv(key))
	if v == "" {
		return fallback
	}
	d, err := time.ParseDuration(v)
	if err != nil {
		return fallback
	}
	return d
}

func floatEnv(key string, fallback float64) float64 {
	v := strings.TrimSpace(os.Getenv(key))
	if v == "" {
		return fallback
	}
	f, err := strconv.ParseFloat(v, 64)
	if err != nil {
		return fallback
	}
	return f
}

func splitCSV(s string) []string {
	parts := strings.Split(s, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p != "" {
			out = append(out, p)
		}
	}
	return out
}
