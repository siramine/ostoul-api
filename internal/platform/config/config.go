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
	Env         string
	HTTPAddr    string
	LogLevel    string
	DatabaseURL string
	JWTSecret   string
	// JWTTTL is access-token lifetime (OSTOUL_JWT_TTL). Defaults: 24h in development, 1h otherwise.
	// Refresh tokens use OSTOUL_JWT_REFRESH_TTL (default 30d) via POST /auth/refresh (D2).
	JWTTTL time.Duration
	// JWTRefreshTTL is refresh-token lifetime (OSTOUL_JWT_REFRESH_TTL). Default 30 days (D2).
	JWTRefreshTTL time.Duration
	// SecretsKey is AES-256 material for at-rest encryption (OSTOUL_SECRETS_KEY).
	// Prefer 32 raw bytes or base64 of 32 bytes. Empty → Encrypt is a no-op (dev only).
	SecretsKey    string
	Store         string // memory | postgres
	MigrationsDir string
	AutoMigrate   bool
	MetricsAddr   string // private /metrics listen addr (api/ingest/worker)
	// OTelEndpoint is the OTLP/HTTP collector URL (OSTOUL_OTEL_ENDPOINT). Empty = traces off (D11).
	OTelEndpoint  string
	Traccar       TraccarConfig
	EventBus      EventBusConfig
	OIDC          OIDCConfig
	Storage       StorageConfig
	Email         EmailConfig
	SMS           SMSConfig
	WebPush       WebPushConfig
	MobilePush    MobilePushConfig
	OTA           OTAConfig
	Stripe        StripeConfig
	OverspeedKmh  float64
	ShutdownGrace time.Duration
	// OSRM is optional road routing (empty URL = disabled).
	OSRM OSRMConfig
	// WSAllowedOrigins are browser origins allowed for fleet WebSocket.
	WSAllowedOrigins []string
	// CORSAllowedOrigins are browser origins for Access-Control-* headers.
	// Defaults to WSAllowedOrigins when unset.
	CORSAllowedOrigins []string
	// AuthLoginRatePerMin caps login/SSO attempts per IP (and per IP+email) per minute.
	AuthLoginRatePerMin int
	// SignupEnabled allows public POST /auth/signup (self-serve tenant create).
	// Disable for invite-only / Admin-provisioned pilots.
	SignupEnabled bool
	// WebBaseURL is the ostoul-web origin used in identity email links.
	WebBaseURL string
	// AllowBillingPlanPatch is break-glass for Admin PATCH /billing/plan when Stripe is live.
	AllowBillingPlanPatch bool
	// AllowQueryAccessToken permits org fleet SSE/WS auth via ?access_token= (IPC W3).
	// Default true only when Env=development; ignored when Env=production (always rejected).
	// School parent /live/stream keeps a temporary EventSource exception regardless.
	AllowQueryAccessToken bool
	// SessionCookies enables Phase B HttpOnly refresh cookie (OSTOUL_SESSION_COOKIES).
	SessionCookies bool
	// Platform control plane (ostoul-control). Routes gated by PlatformEnabled.
	PlatformEnabled            bool
	PlatformCORSAllowedOrigins []string
	PlatformIPAllowlist        []string
	PlatformAccessTTL          time.Duration
	PlatformRefreshTTL         time.Duration
	// PositionEventSlim (OSTOUL_POSITION_EVENT_SLIM) writes allowlisted attributes only
	// on position.received outbox/Kafka payloads. Default on (TSO S1; measured 2026-08-25).
	PositionEventSlim bool
	// AttrAllowlist (OSTOUL_ATTR_ALLOWLIST) drops unknown keys at Traccar normalize.
	// Default on (TSO S2).
	AttrAllowlist bool
	// GeofenceTransitionUpsert (OSTOUL_GEOFENCE_TRANSITION_UPSERT) writes
	// vehicle_geofence_state only on inside/outside change. Default on (TSO S3).
	GeofenceTransitionUpsert bool
	// HistorySignificantChange (OSTOUL_HISTORY_SIGNIFICANT_CHANGE) gates positions+outbox
	// while always updating VCS. Default on (TSO S5; cold/trip exceptions apply).
	HistorySignificantChange bool
	HistoryMoveM             float64
	HistorySpeedDeltaKmh     float64
	HistoryHeartbeat         time.Duration
	// HistoryTiered (OSTOUL_HISTORY_TIERED) unions positions_1min for ranges older than
	// HistoryHotWindow and enables raw prune after the hot window. Default on (TSO S6).
	HistoryTiered    bool
	HistoryHotWindow time.Duration
	// VerticalFanoutFilter (OSTOUL_VERTICAL_FANOUT_FILTER) enables TTL relevance caches
	// on vertical position consumers (TSO S7.2). Default on after S5/S6 measure.
	VerticalFanoutFilter    bool
	VerticalFanoutFilterTTL time.Duration
}

// StripeConfig enables Checkout + Customer Portal when SecretKey is set.
type StripeConfig struct {
	SecretKey         string
	WebhookSecret     string
	PriceStarter      string
	PriceProfessional string
	PriceEnterprise   string
	SuccessURL        string
	CancelURL         string
	PortalReturnURL   string
}

func (c StripeConfig) Configured() bool {
	return strings.TrimSpace(c.SecretKey) != ""
}

// OTAConfig controls firmware campaign ack timeouts.
type OTAConfig struct {
	AckTimeout time.Duration
}

// EmailConfig is SMTP outbound mail. Configured when Host and From are set.
type EmailConfig struct {
	SMTPHost     string
	SMTPPort     int
	SMTPUser     string
	SMTPPassword string
	From         string
}

func (c EmailConfig) Configured() bool {
	return strings.TrimSpace(c.SMTPHost) != "" && strings.TrimSpace(c.From) != ""
}

// SMSConfig is Twilio outbound SMS. Configured when SID, token, and From are set.
type SMSConfig struct {
	TwilioAccountSID string
	TwilioAuthToken  string
	From             string
}

func (c SMSConfig) Configured() bool {
	return strings.TrimSpace(c.TwilioAccountSID) != "" &&
		strings.TrimSpace(c.TwilioAuthToken) != "" &&
		strings.TrimSpace(c.From) != ""
}

// WebPushConfig is VAPID Web Push. Configured when public + private keys are set.
type WebPushConfig struct {
	PublicKey  string
	PrivateKey string
	Subject    string // mailto: or https: contact
}

func (c WebPushConfig) Configured() bool {
	return strings.TrimSpace(c.PublicKey) != "" && strings.TrimSpace(c.PrivateKey) != ""
}

// MobilePushConfig is FCM HTTP v1 + APNs token auth for native apps (M0).
// Unset credentials → register still works; send path no-ops.
type MobilePushConfig struct {
	FCMProjectID        string
	FCMCredentialsJSON  string // service-account JSON (preferred over file in k8s secrets)
	FCMCredentialsFile  string
	APNsKeyID           string
	APNsTeamID          string
	APNsKeyPEM          string
	APNsKeyFile         string
	APNsProduction      bool
	APNsTopicFleetManager  string
	APNsTopicOstoulDriver  string
	APNsTopicSchoolParent  string
	APNsTopicOstoulInstall string
}

func (c MobilePushConfig) FCMConfigured() bool {
	return strings.TrimSpace(c.FCMCredentialsJSON) != "" || strings.TrimSpace(c.FCMCredentialsFile) != ""
}

func (c MobilePushConfig) APNsConfigured() bool {
	hasKey := strings.TrimSpace(c.APNsKeyPEM) != "" || strings.TrimSpace(c.APNsKeyFile) != ""
	return hasKey && strings.TrimSpace(c.APNsKeyID) != "" && strings.TrimSpace(c.APNsTeamID) != ""
}

// StorageConfig selects S3 when Bucket is set; otherwise local disk.
type StorageConfig struct {
	S3Bucket          string
	S3Region          string
	S3AccessKeyID     string
	S3SecretAccessKey string
	S3Endpoint        string
	S3ForcePathStyle  bool
	LocalDir          string
	MaxImageBytes     int64
	MaxDocumentBytes  int64
}

type TraccarConfig struct {
	BaseURL          string
	APIToken         string
	Email            string // optional; used to mint/refresh API token (local bootstrap)
	Password         string
	WebhookSecret    string
	Enabled          bool
	BackfillInterval time.Duration // 0 = disabled; polls GET /api/positions for gap fill
	// WebhookAsync enqueues bodies to Kafka PositionsRawTopic instead of sync Bridge work.
	WebhookAsync bool
	// WebhookAuditRate is 0..1 fraction of accepted/ignored audits (errors always audited).
	WebhookAuditRate float64
	// MappingCacheTTL caches device_mappings lookups (0 = default 5m; negative disables).
	MappingCacheTTL time.Duration
}

type EventBusConfig struct {
	Driver            string // memory | kafka
	Brokers           []string
	Topic             string
	DLQTopic          string
	PositionsRawTopic string // async webhook bodies (Traccar → Ostoul)
	// PositionsRawDLQTopic receives poison / exhausted raw webhook bodies.
	PositionsRawDLQTopic string
	// RawWebhookConsumerGroup is the Kafka consumer group for positions.raw.
	RawWebhookConsumerGroup string
	// RawWebhookConsumerConcurrency is same-group readers per process (≤ partitions).
	RawWebhookConsumerConcurrency int
	// RawApplyBatchSize is max Kafka messages per Postgres apply TX (amortizes commit).
	RawApplyBatchSize int
	// RawApplyBatchWait is linger time collecting messages after the first fetch.
	RawApplyBatchWait time.Duration
	// WriteTimeout bounds synchronous Kafka publishes (webhook enqueue, outbox).
	WriteTimeout time.Duration
}

type OIDCConfig struct {
	Issuer   string
	Audience string
}

// OSRMConfig is the shared Morocco (or other) osrm-routed endpoint.
// Empty URL disables routing for API/worker; simulate falls back via OSTOUL_SIM_OSRM_URL.
type OSRMConfig struct {
	URL         string
	Timeout     time.Duration // default 2s
	Profile     string        // OSRM profile path segment; default driving
	GeometryTTL time.Duration // in-process job + public-track route geometry cache; default 120s
}

func (c OSRMConfig) Configured() bool {
	return strings.TrimSpace(c.URL) != ""
}

func Load() (Config, error) {
	_ = loadDotEnv(".env")

	env := getenv("OSTOUL_ENV", "development")
	cfg := Config{
		Env:                   env,
		HTTPAddr:              getenv("OSTOUL_HTTP_ADDR", ":8080"),
		LogLevel:              getenv("OSTOUL_LOG_LEVEL", "info"),
		DatabaseURL:           os.Getenv("OSTOUL_DATABASE_URL"),
		JWTSecret:             getenv("OSTOUL_JWT_SECRET", "dev-only-change-me"),
		JWTTTL:                durationEnv("OSTOUL_JWT_TTL", 0),
		JWTRefreshTTL:         durationEnv("OSTOUL_JWT_REFRESH_TTL", 0),
		SecretsKey:            os.Getenv("OSTOUL_SECRETS_KEY"),
		Store:                 getenv("OSTOUL_STORE", "postgres"),
		MigrationsDir:         getenv("OSTOUL_MIGRATIONS_DIR", "migrations"),
		AutoMigrate:           boolEnv("OSTOUL_AUTO_MIGRATE", true),
		MetricsAddr:           getenv("OSTOUL_METRICS_ADDR", ""),
		OTelEndpoint:          strings.TrimSpace(os.Getenv("OSTOUL_OTEL_ENDPOINT")),
		ShutdownGrace:         durationEnv("OSTOUL_SHUTDOWN_GRACE", 15*time.Second),
		OverspeedKmh:          floatEnv("OSTOUL_OVERSPEED_KMH", 120),
		WSAllowedOrigins:      splitCSV(os.Getenv("OSTOUL_WS_ALLOWED_ORIGINS")),
		CORSAllowedOrigins:    splitCSV(os.Getenv("OSTOUL_CORS_ALLOWED_ORIGINS")),
		AuthLoginRatePerMin:   intEnv("OSTOUL_AUTH_LOGIN_RATE_PER_MIN", 10),
		SignupEnabled:         boolEnv("OSTOUL_SIGNUP_ENABLED", true),
		WebBaseURL:            getenv("OSTOUL_WEB_BASE_URL", ""),
		AllowBillingPlanPatch: boolEnv("OSTOUL_ALLOW_BILLING_PLAN_PATCH", false),
		// Org query JWT: default on in development only; staging/prod default off (prod hard-rejects).
		AllowQueryAccessToken: boolEnv("OSTOUL_ALLOW_QUERY_ACCESS_TOKEN", strings.EqualFold(env, "development")),
		SessionCookies:        boolEnv("OSTOUL_SESSION_COOKIES", false),
		PlatformEnabled:       boolEnv("OSTOUL_PLATFORM_ENABLED", false),
		PlatformCORSAllowedOrigins: splitCSV(os.Getenv("OSTOUL_PLATFORM_CORS_ORIGINS")),
		PlatformIPAllowlist:   splitCSV(os.Getenv("OSTOUL_PLATFORM_IP_ALLOWLIST")),
		PlatformAccessTTL:     durationEnv("OSTOUL_PLATFORM_ACCESS_TTL", 15*time.Minute),
		PlatformRefreshTTL:    durationEnv("OSTOUL_PLATFORM_REFRESH_TTL", 8*time.Hour),
		PositionEventSlim:        boolEnv("OSTOUL_POSITION_EVENT_SLIM", true),
		AttrAllowlist:            boolEnv("OSTOUL_ATTR_ALLOWLIST", true),
		GeofenceTransitionUpsert: boolEnv("OSTOUL_GEOFENCE_TRANSITION_UPSERT", true),
		HistorySignificantChange: boolEnv("OSTOUL_HISTORY_SIGNIFICANT_CHANGE", true),
		HistoryMoveM:             floatEnv("OSTOUL_HISTORY_MOVE_M", 25),
		HistorySpeedDeltaKmh:     floatEnv("OSTOUL_HISTORY_SPEED_DELTA_KMH", 3),
		HistoryHeartbeat:         durationEnv("OSTOUL_HISTORY_HEARTBEAT", 10*time.Minute),
		HistoryTiered:            boolEnv("OSTOUL_HISTORY_TIERED", true),
		HistoryHotWindow:         durationEnv("OSTOUL_HISTORY_HOT_WINDOW", 7*24*time.Hour),
		VerticalFanoutFilter:     boolEnv("OSTOUL_VERTICAL_FANOUT_FILTER", true),
		VerticalFanoutFilterTTL:  durationEnv("OSTOUL_VERTICAL_FANOUT_FILTER_TTL", 60*time.Second),
		Traccar: TraccarConfig{
			BaseURL:          getenv("OSTOUL_TRACCAR_BASE_URL", "http://localhost:8082"),
			APIToken:         os.Getenv("OSTOUL_TRACCAR_API_TOKEN"),
			Email:            os.Getenv("OSTOUL_TRACCAR_EMAIL"),
			Password:         os.Getenv("OSTOUL_TRACCAR_PASSWORD"),
			WebhookSecret:    os.Getenv("OSTOUL_TRACCAR_WEBHOOK_SECRET"),
			Enabled:          boolEnv("OSTOUL_TRACCAR_ENABLED", false),
			BackfillInterval: durationEnv("OSTOUL_TRACCAR_BACKFILL_INTERVAL", 0),
			WebhookAsync:     boolEnv("OSTOUL_TRACCAR_WEBHOOK_ASYNC", false),
			WebhookAuditRate: floatEnv("OSTOUL_TRACCAR_WEBHOOK_AUDIT_RATE", 0.01),
			MappingCacheTTL:  durationEnv("OSTOUL_MAPPING_CACHE_TTL", 5*time.Minute),
		},
		EventBus: EventBusConfig{
			Driver:                        getenv("OSTOUL_EVENTBUS_DRIVER", "memory"),
			Brokers:                       splitCSV(getenv("OSTOUL_KAFKA_BROKERS", "localhost:9092")),
			Topic:                         getenv("OSTOUL_KAFKA_TOPIC", "ostoul.events"),
			DLQTopic:                      getenv("OSTOUL_KAFKA_DLQ_TOPIC", "ostoul.events.dlq"),
			PositionsRawTopic:             getenv("OSTOUL_KAFKA_POSITIONS_RAW_TOPIC", "ostoul.positions.raw"),
			PositionsRawDLQTopic:          getenv("OSTOUL_KAFKA_POSITIONS_RAW_DLQ_TOPIC", "ostoul.positions.raw.dlq"),
			RawWebhookConsumerGroup:       getenv("OSTOUL_RAW_WEBHOOK_CONSUMER_GROUP", "ostoul-webhook-raw"),
			RawWebhookConsumerConcurrency: intEnv("OSTOUL_RAW_WEBHOOK_CONSUMER_CONCURRENCY", 8),
			RawApplyBatchSize:             intEnv("OSTOUL_RAW_APPLY_BATCH_SIZE", 8),
			RawApplyBatchWait:             durationEnv("OSTOUL_RAW_APPLY_BATCH_WAIT", 25*time.Millisecond),
			WriteTimeout:                  durationEnv("OSTOUL_KAFKA_WRITE_TIMEOUT", 5*time.Second),
		},
		OIDC: OIDCConfig{
			Issuer:   os.Getenv("OSTOUL_OIDC_ISSUER"),
			Audience: os.Getenv("OSTOUL_OIDC_AUDIENCE"),
		},
		Storage: StorageConfig{
			S3Bucket:          os.Getenv("OSTOUL_S3_BUCKET"),
			S3Region:          getenv("OSTOUL_S3_REGION", ""),
			S3AccessKeyID:     os.Getenv("OSTOUL_S3_ACCESS_KEY_ID"),
			S3SecretAccessKey: os.Getenv("OSTOUL_S3_SECRET_ACCESS_KEY"),
			S3Endpoint:        os.Getenv("OSTOUL_S3_ENDPOINT"),
			S3ForcePathStyle:  boolEnv("OSTOUL_S3_FORCE_PATH_STYLE", false),
			LocalDir:          getenv("OSTOUL_STORAGE_LOCAL_DIR", "./data/uploads"),
			MaxImageBytes:     int64Env("OSTOUL_UPLOAD_MAX_IMAGE_BYTES", 5<<20),
			MaxDocumentBytes:  int64Env("OSTOUL_UPLOAD_MAX_DOC_BYTES", 10<<20),
		},
		Email: EmailConfig{
			SMTPHost:     os.Getenv("OSTOUL_EMAIL_SMTP_HOST"),
			SMTPPort:     intEnv("OSTOUL_EMAIL_SMTP_PORT", 587),
			SMTPUser:     os.Getenv("OSTOUL_EMAIL_SMTP_USER"),
			SMTPPassword: os.Getenv("OSTOUL_EMAIL_SMTP_PASSWORD"),
			From:         os.Getenv("OSTOUL_EMAIL_FROM"),
		},
		SMS: SMSConfig{
			TwilioAccountSID: os.Getenv("OSTOUL_SMS_TWILIO_ACCOUNT_SID"),
			TwilioAuthToken:  os.Getenv("OSTOUL_SMS_TWILIO_AUTH_TOKEN"),
			From:             os.Getenv("OSTOUL_SMS_FROM"),
		},
		WebPush: WebPushConfig{
			PublicKey:  os.Getenv("OSTOUL_VAPID_PUBLIC_KEY"),
			PrivateKey: os.Getenv("OSTOUL_VAPID_PRIVATE_KEY"),
			Subject:    getenv("OSTOUL_VAPID_SUBJECT", "mailto:ops@ostoul.com"),
		},
		MobilePush: MobilePushConfig{
			FCMProjectID:           os.Getenv("OSTOUL_FCM_PROJECT_ID"),
			FCMCredentialsJSON:     os.Getenv("OSTOUL_FCM_CREDENTIALS_JSON"),
			FCMCredentialsFile:     os.Getenv("OSTOUL_FCM_CREDENTIALS_FILE"),
			APNsKeyID:              os.Getenv("OSTOUL_APNS_KEY_ID"),
			APNsTeamID:             os.Getenv("OSTOUL_APNS_TEAM_ID"),
			APNsKeyPEM:             os.Getenv("OSTOUL_APNS_KEY_PEM"),
			APNsKeyFile:            os.Getenv("OSTOUL_APNS_KEY_FILE"),
			APNsProduction:         boolEnv("OSTOUL_APNS_PRODUCTION", false),
			APNsTopicFleetManager:  getenv("OSTOUL_APNS_TOPIC_FLEET_MANAGER", "ma.ostoul.fleet"),
			APNsTopicOstoulDriver:  getenv("OSTOUL_APNS_TOPIC_OSTOUL_DRIVER", "ma.ostoul.driver"),
			APNsTopicSchoolParent:  getenv("OSTOUL_APNS_TOPIC_SCHOOL_PARENT", "ma.ostoul.guardian"),
			APNsTopicOstoulInstall: getenv("OSTOUL_APNS_TOPIC_OSTOUL_INSTALL", "ma.ostoul.install"),
		},
		OTA: OTAConfig{
			AckTimeout: durationEnv("OSTOUL_OTA_ACK_TIMEOUT", 24*time.Hour),
		},
		Stripe: StripeConfig{
			SecretKey:         os.Getenv("OSTOUL_STRIPE_SECRET_KEY"),
			WebhookSecret:     os.Getenv("OSTOUL_STRIPE_WEBHOOK_SECRET"),
			PriceStarter:      os.Getenv("OSTOUL_STRIPE_PRICE_STARTER"),
			PriceProfessional: os.Getenv("OSTOUL_STRIPE_PRICE_PROFESSIONAL"),
			PriceEnterprise:   os.Getenv("OSTOUL_STRIPE_PRICE_ENTERPRISE"),
			SuccessURL:        getenv("OSTOUL_STRIPE_SUCCESS_URL", "http://localhost:5173/billing?checkout=success"),
			CancelURL:         getenv("OSTOUL_STRIPE_CANCEL_URL", "http://localhost:5173/billing?checkout=cancel"),
			PortalReturnURL:   getenv("OSTOUL_STRIPE_PORTAL_RETURN_URL", "http://localhost:5173/billing"),
		},
		OSRM: OSRMConfig{
			URL:         strings.TrimSpace(os.Getenv("OSTOUL_OSRM_URL")),
			Timeout:     durationEnv("OSTOUL_OSRM_TIMEOUT", 2*time.Second),
			Profile:     getenv("OSTOUL_OSRM_PROFILE", "driving"),
			GeometryTTL: time.Duration(intEnv("OSTOUL_OSRM_GEOMETRY_TTL_SEC", 120)) * time.Second,
		},
	}

	if cfg.Env == "production" {
		if cfg.JWTSecret == "dev-only-change-me" {
			return Config{}, fmt.Errorf("OSTOUL_JWT_SECRET must be set in production")
		}
		if len(cfg.JWTSecret) < 32 {
			return Config{}, fmt.Errorf("OSTOUL_JWT_SECRET must be at least 32 characters in production")
		}
		if strings.Contains(strings.ToLower(cfg.DatabaseURL), "sslmode=disable") &&
			!boolEnv("OSTOUL_ALLOW_INSECURE_DB", false) {
			return Config{}, fmt.Errorf("OSTOUL_DATABASE_URL must not use sslmode=disable in production (set OSTOUL_ALLOW_INSECURE_DB=true only for private-network break-glass)")
		}
		if cfg.AutoMigrate && !boolEnv("OSTOUL_ALLOW_AUTO_MIGRATE", false) {
			return Config{}, fmt.Errorf("OSTOUL_AUTO_MIGRATE must be false in production (run ostoul-migrate before start; set OSTOUL_ALLOW_AUTO_MIGRATE=true only as break-glass)")
		}
		if cfg.LogLevel == "debug" {
			cfg.LogLevel = "info"
		}
		if cfg.Stripe.Configured() {
			if err := rejectLocalhostStripeURL("OSTOUL_STRIPE_SUCCESS_URL", cfg.Stripe.SuccessURL); err != nil {
				return Config{}, err
			}
			if err := rejectLocalhostStripeURL("OSTOUL_STRIPE_CANCEL_URL", cfg.Stripe.CancelURL); err != nil {
				return Config{}, err
			}
			if err := rejectLocalhostStripeURL("OSTOUL_STRIPE_PORTAL_RETURN_URL", cfg.Stripe.PortalReturnURL); err != nil {
				return Config{}, err
			}
		}
	}
	if cfg.Env != "development" && cfg.Traccar.Enabled {
		sec := strings.TrimSpace(cfg.Traccar.WebhookSecret)
		if sec == "" || sec == "dev-webhook-secret" {
			return Config{}, fmt.Errorf("OSTOUL_TRACCAR_WEBHOOK_SECRET must be set to a non-dev value when Traccar is enabled outside development")
		}
	}
	if cfg.Env == "development" && len(cfg.WSAllowedOrigins) == 0 {
		// ostoul-web :5173 and Expo web (Metro port hops: 8081, 8084, …)
		cfg.WSAllowedOrigins = []string{"http://localhost:*", "http://127.0.0.1:*"}
	}
	if cfg.Env == "production" && len(cfg.WSAllowedOrigins) == 0 {
		return Config{}, fmt.Errorf("OSTOUL_WS_ALLOWED_ORIGINS must be set in production")
	}
	if len(cfg.CORSAllowedOrigins) == 0 {
		cfg.CORSAllowedOrigins = append([]string(nil), cfg.WSAllowedOrigins...)
	}
	cfg.CORSAllowedOrigins = mergeOrigins(cfg.CORSAllowedOrigins, cfg.PlatformCORSAllowedOrigins)
	if cfg.AuthLoginRatePerMin <= 0 {
		cfg.AuthLoginRatePerMin = 10
	}
	if cfg.JWTTTL <= 0 {
		if cfg.Env == "development" {
			cfg.JWTTTL = 24 * time.Hour
		} else {
			cfg.JWTTTL = time.Hour
		}
	}
	if cfg.JWTRefreshTTL <= 0 {
		cfg.JWTRefreshTTL = 30 * 24 * time.Hour
	}
	if strings.TrimSpace(cfg.WebBaseURL) == "" {
		if cfg.Env == "production" {
			return Config{}, fmt.Errorf("OSTOUL_WEB_BASE_URL must be set in production")
		}
		cfg.WebBaseURL = "http://localhost:5173"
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

func int64Env(key string, fallback int64) int64 {
	v := strings.TrimSpace(os.Getenv(key))
	if v == "" {
		return fallback
	}
	n, err := strconv.ParseInt(v, 10, 64)
	if err != nil {
		return fallback
	}
	return n
}

func intEnv(key string, fallback int) int {
	v := strings.TrimSpace(os.Getenv(key))
	if v == "" {
		return fallback
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return fallback
	}
	return n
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

func mergeOrigins(base, extra []string) []string {
	if len(extra) == 0 {
		return base
	}
	seen := make(map[string]struct{}, len(base)+len(extra))
	out := make([]string, 0, len(base)+len(extra))
	for _, o := range base {
		o = strings.TrimSpace(o)
		if o == "" {
			continue
		}
		if _, ok := seen[o]; ok {
			continue
		}
		seen[o] = struct{}{}
		out = append(out, o)
	}
	for _, o := range extra {
		o = strings.TrimSpace(o)
		if o == "" {
			continue
		}
		if _, ok := seen[o]; ok {
			continue
		}
		seen[o] = struct{}{}
		out = append(out, o)
	}
	return out
}

func rejectLocalhostStripeURL(name, raw string) error {
	u := strings.ToLower(strings.TrimSpace(raw))
	if u == "" {
		return nil
	}
	if strings.Contains(u, "localhost") || strings.Contains(u, "127.0.0.1") {
		return fmt.Errorf("%s must not use localhost/127.0.0.1 in production when Stripe is configured", name)
	}
	return nil
}
