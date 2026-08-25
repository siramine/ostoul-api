package main

import (
	"context"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5"
	alertspg "github.com/ostoul/ostoul-api/internal/alerts/postgres"
	analyticspg "github.com/ostoul/ostoul-api/internal/analytics/postgres"
	"github.com/ostoul/ostoul-api/internal/app/memory"
	"github.com/ostoul/ostoul-api/internal/auth"
	authpg "github.com/ostoul/ostoul-api/internal/auth/postgres"
	"github.com/ostoul/ostoul-api/internal/billing"
	billingpg "github.com/ostoul/ostoul-api/internal/billing/postgres"
	"github.com/ostoul/ostoul-api/internal/bootstrap"
	branchespg "github.com/ostoul/ostoul-api/internal/branches/postgres"
	catalogpg "github.com/ostoul/ostoul-api/internal/catalog/postgres"
	otaworker "github.com/ostoul/ostoul-api/internal/catalog/worker"
	coldchainpg "github.com/ostoul/ostoul-api/internal/coldchain/postgres"
	compliancefilingpg "github.com/ostoul/ostoul-api/internal/compliancefiling/postgres"
	complianceworkspacepg "github.com/ostoul/ostoul-api/internal/complianceworkspace/postgres"
	constructionpg "github.com/ostoul/ostoul-api/internal/construction/postgres"
	"github.com/ostoul/ostoul-api/internal/devices"
	devicespg "github.com/ostoul/ostoul-api/internal/devices/postgres"
	dispatchpg "github.com/ostoul/ostoul-api/internal/dispatch/postgres"
	dispatchopspg "github.com/ostoul/ostoul-api/internal/dispatchops/postgres"
	drivercompliancepg "github.com/ostoul/ostoul-api/internal/drivercompliance/postgres"
	driversafetypg "github.com/ostoul/ostoul-api/internal/driversafety/postgres"
	membus "github.com/ostoul/ostoul-api/internal/eventbus/memory"
	exportspg "github.com/ostoul/ostoul-api/internal/exports/postgres"
	exportworker "github.com/ostoul/ostoul-api/internal/exports/worker"
	fieldservicepg "github.com/ostoul/ostoul-api/internal/fieldservice/postgres"
	"github.com/ostoul/ostoul-api/internal/flags"
	flagspg "github.com/ostoul/ostoul-api/internal/flags/postgres"
	fleetspg "github.com/ostoul/ostoul-api/internal/fleets/postgres"
	fuelanalyticspg "github.com/ostoul/ostoul-api/internal/fuelanalytics/postgres"
	gdprpg "github.com/ostoul/ostoul-api/internal/gdpr/postgres"
	gdprworker "github.com/ostoul/ostoul-api/internal/gdpr/worker"
	geopg "github.com/ostoul/ostoul-api/internal/geofences/postgres"
	governancepg "github.com/ostoul/ostoul-api/internal/governance/postgres"
	hardwarelifecyclepg "github.com/ostoul/ostoul-api/internal/hardwarelifecycle/postgres"
	immobilizepg "github.com/ostoul/ostoul-api/internal/immobilize/postgres"
	"github.com/ostoul/ostoul-api/internal/ingestion"
	installationpg "github.com/ostoul/ostoul-api/internal/installations/postgres"
	inventorypg "github.com/ostoul/ostoul-api/internal/inventory/postgres"
	maintenancepg "github.com/ostoul/ostoul-api/internal/maintenance/postgres"
	"github.com/ostoul/ostoul-api/internal/notifications"
	notifypg "github.com/ostoul/ostoul-api/internal/notifications/postgres"
	"github.com/ostoul/ostoul-api/internal/notifications/smtpmail"
	onboardingpg "github.com/ostoul/ostoul-api/internal/onboarding/postgres"
	"github.com/ostoul/ostoul-api/internal/outbox"
	"github.com/ostoul/ostoul-api/internal/platform/config"
	"github.com/ostoul/ostoul-api/internal/platform/db"
	"github.com/ostoul/ostoul-api/internal/platform/httpx"
	"github.com/ostoul/ostoul-api/internal/platform/logx"
	"github.com/ostoul/ostoul-api/internal/platform/migrate"
	"github.com/ostoul/ostoul-api/internal/platform/observ"
	"github.com/ostoul/ostoul-api/internal/platform/ratelimit"
	"github.com/ostoul/ostoul-api/internal/platform/secrets"
	"github.com/ostoul/ostoul-api/internal/platform/storage"
	"github.com/ostoul/ostoul-api/internal/platform/ttlcache"
	platformauth "github.com/ostoul/ostoul-api/internal/platformcontrol/auth"
	platformpg "github.com/ostoul/ostoul-api/internal/platformcontrol/postgres"
	portalpg "github.com/ostoul/ostoul-api/internal/portal/postgres"
	"github.com/ostoul/ostoul-api/internal/realtime"
	reliabilitypg "github.com/ostoul/ostoul-api/internal/reliability/postgres"
	rentalpg "github.com/ostoul/ostoul-api/internal/rental/postgres"
	reportspg "github.com/ostoul/ostoul-api/internal/reports/postgres"
	retentionpg "github.com/ostoul/ostoul-api/internal/retention/postgres"
	rolespg "github.com/ostoul/ostoul-api/internal/roles/postgres"
	"github.com/ostoul/ostoul-api/internal/routing"
	savedviewspg "github.com/ostoul/ostoul-api/internal/savedviews/postgres"
	schoolpg "github.com/ostoul/ostoul-api/internal/school/postgres"
	"github.com/ostoul/ostoul-api/internal/scim"
	supportpg "github.com/ostoul/ostoul-api/internal/support/postgres"
	"github.com/ostoul/ostoul-api/internal/telemetry"
	telempg "github.com/ostoul/ostoul-api/internal/telemetry/postgres"
	"github.com/ostoul/ostoul-api/internal/traccar"
	trackinglinkspg "github.com/ostoul/ostoul-api/internal/trackinglinks/postgres"
	v1 "github.com/ostoul/ostoul-api/internal/transport/http/v1"
	tripspg "github.com/ostoul/ostoul-api/internal/trips/postgres"
	vehiclespg "github.com/ostoul/ostoul-api/internal/vehicles/postgres"
	warrantypg "github.com/ostoul/ostoul-api/internal/warranty/postgres"
	wastepg "github.com/ostoul/ostoul-api/internal/waste/postgres"
	webhookspg "github.com/ostoul/ostoul-api/internal/webhooks/postgres"
	webhookworker "github.com/ostoul/ostoul-api/internal/webhooks/worker"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		slog.Error("config", "err", err)
		os.Exit(1)
	}
	log := logx.New(cfg.LogLevel)
	slog.SetDefault(log)

	metrics := observ.NewRegistry("ostoul-api")

	blobStore, storeDriver, err := storage.NewFromConfig(storage.Config{
		S3: storage.S3Config{
			Bucket:          cfg.Storage.S3Bucket,
			Region:          cfg.Storage.S3Region,
			AccessKeyID:     cfg.Storage.S3AccessKeyID,
			SecretAccessKey: cfg.Storage.S3SecretAccessKey,
			Endpoint:        cfg.Storage.S3Endpoint,
			ForcePathStyle:  cfg.Storage.S3ForcePathStyle,
		},
		LocalDir:         cfg.Storage.LocalDir,
		MaxImageBytes:    cfg.Storage.MaxImageBytes,
		MaxDocumentBytes: cfg.Storage.MaxDocumentBytes,
	})
	if err != nil {
		log.Error("storage", "err", err)
		os.Exit(1)
	}
	log.Info("storage ready", "driver", storeDriver)

	ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer cancel()

	shutdownTracing := observ.InitTracing(ctx, "ostoul-api", cfg.OTelEndpoint, cfg.Env)
	defer func() {
		flushCtx, flushCancel := context.WithTimeout(context.Background(), cfg.ShutdownGrace)
		defer flushCancel()
		_ = shutdownTracing(flushCtx)
	}()

	var (
		apiDeps v1.Dependencies
		bridge  *traccar.Bridge
	)

	router := routing.New(routing.Config{
		BaseURL: cfg.OSRM.URL,
		Timeout: cfg.OSRM.Timeout,
		Profile: cfg.OSRM.Profile,
	})
	if routing.Enabled(router) {
		log.Info("osrm routing enabled", "url", cfg.OSRM.URL, "profile", cfg.OSRM.Profile, "timeout", cfg.OSRM.Timeout.String())
	} else {
		log.Info("osrm routing disabled (set OSTOUL_OSRM_URL)")
	}

	jwtMgr := auth.NewJWTManager(cfg.JWTSecret, cfg.JWTTTL)
	oidcAuth := auth.NewJWKSAuthenticator(auth.OIDCConfig{Issuer: cfg.OIDC.Issuer, Audience: cfg.OIDC.Audience})
	composers := []auth.Authenticator{jwtMgr}
	if oidcAuth.Enabled() {
		composers = append(composers, oidcAuth)
	}

	if cfg.Store == "memory" {
		composite := auth.Composite{Authns: composers}
		bus := membus.New()
		store := telemetry.NewMemoryStore()
		pipeline := &ingestion.Pipeline{Store: store, Bus: bus, SlimPositionEvent: cfg.PositionEventSlim}
		mapper := traccar.NewStubMapper()
		bridge = &traccar.Bridge{
			Mapper: mapper, Normalizer: traccar.DefaultNormalizer{
				AttrAllowlist: cfg.AttrAllowlist,
				Metrics:       metrics,
			}, Pipeline: pipeline, Commands: traccar.NoopCommandClient{},
		}
		apiDeps = v1.Dependencies{
			Auth: composite, AuthSvc: &auth.AppService{JWT: jwtMgr, Authn: composite},
			Fleets: memory.NewFleetService(), Vehicles: memory.NewVehicleService(),
			Devices: memory.NewDeviceService(), Alerts: memory.NewAlertService(),
			Pipeline: pipeline,
			Storage:  blobStore, MaxImageBytes: cfg.Storage.MaxImageBytes, MaxDocumentBytes: cfg.Storage.MaxDocumentBytes,
			Env: cfg.Env, WSAllowedOrigins: cfg.WSAllowedOrigins,
			AuthLoginLimiter:      ratelimit.New(time.Minute, cfg.AuthLoginRatePerMin),
			SchoolPosLimiter:      ratelimit.New(time.Minute, 60),
			SignupEnabled:         false,
			AllowBillingPlanPatch: cfg.AllowBillingPlanPatch,
			AllowQueryAccessToken: cfg.AllowQueryAccessToken,
			SessionCookies:        cfg.SessionCookies,
			Metrics:               metrics,
			Routing:               router,
			JobRouteCacheTTL:      cfg.OSRM.GeometryTTL,
		}
	} else {
		if cfg.AutoMigrate {
			if err := migrate.Up(cfg.DatabaseURL, cfg.MigrationsDir); err != nil {
				log.Error("migrate", "err", err)
				os.Exit(1)
			}
		}
		pool, err := db.Connect(ctx, cfg.DatabaseURL)
		if err != nil {
			log.Error("db", "err", err)
			os.Exit(1)
		}
		defer pool.Close()

		stateStore := &vehiclespg.StateStore{Pool: pool}
		posStore := &telempg.Store{
			Pool: pool,
			TieredHistory:    cfg.HistoryTiered,
			HistoryHotWindow: cfg.HistoryHotWindow,
			AfterPositionsTx: func(ctx context.Context, tx pgx.Tx, positions []telemetry.Position) error {
				ins := make([]vehiclespg.PositionUpdate, len(positions))
				for i, p := range positions {
					ins[i] = vehiclespg.PositionUpdate{
						VehicleID:  p.VehicleID,
						TenantID:   p.TenantID,
						DeviceID:   p.DeviceID,
						Lat:        p.Lat,
						Lng:        p.Lng,
						SpeedKmh:   p.SpeedKmh,
						Heading:    p.Heading,
						Ignition:   p.Ignition,
						Attributes: p.Attributes,
						OccurredAt: p.RecordedAt,
					}
				}
				return stateStore.ApplyPositionsInTxIngest(ctx, tx, ins)
			},
		}
		outBus := &outbox.BusPublisher{Pool: pool}
		pipeline := &ingestion.Pipeline{
			Store: posStore, Bus: outBus, SlimPositionEvent: cfg.PositionEventSlim,
			HistorySignificantChange: cfg.HistorySignificantChange,
			HistoryGate: telemetry.HistoryGateConfig{
				MoveM: cfg.HistoryMoveM, SpeedDeltaKmh: cfg.HistorySpeedDeltaKmh, Heartbeat: cfg.HistoryHeartbeat,
			},
		}
		if cfg.HistorySignificantChange {
			pipeline.HistoryLookup = &telempg.HistoryGateLookup{
				Pool: pool, ExceptionCache: ttlcache.New[bool](30 * time.Second),
			}
		}
		var mapper devices.Mapper = &devicespg.Mapper{Pool: pool}
		if cfg.Traccar.MappingCacheTTL >= 0 {
			ttl := cfg.Traccar.MappingCacheTTL
			if ttl == 0 {
				ttl = 5 * time.Minute
			}
			mapper = devices.NewCachedMapper(mapper, ttl)
		}
		var cmds traccar.CommandClient = traccar.NoopCommandClient{}
		var deviceCmds devices.CommandPort
		if cfg.Traccar.APIToken != "" {
			httpClient := traccar.NewHTTPCommandClient(cfg.Traccar.BaseURL, cfg.Traccar.APIToken)
			cmds = httpClient
			deviceCmds = &traccar.DeviceCommands{Mapper: mapper, Client: httpClient, Devices: httpClient}
		}
		bridge = &traccar.Bridge{
			Mapper: mapper, Normalizer: traccar.DefaultNormalizer{
				AttrAllowlist: cfg.AttrAllowlist,
				Metrics:       metrics,
			}, Pipeline: pipeline, Commands: cmds,
		}

		catalogSecrets, err := secrets.New(cfg.SecretsKey)
		if err != nil {
			log.Error("secrets key", "err", err)
			os.Exit(1)
		}
		catalogRepo := &catalogpg.CatalogRepo{Pool: pool, Secrets: catalogSecrets}
		composers = append(composers, &auth.APIKeyAuthenticator{Keys: catalogRepo})
		denylist := &authpg.DenylistRepo{Pool: pool}
		jwtMgr.Denylist = denylist
		composite := auth.Composite{Authns: composers}

		users := &authpg.UserRepo{Pool: pool}
		tokenRepo := &authpg.TokenRepo{Pool: pool}
		authSvc := &auth.AppService{
			Users: users, Passwords: users, JWT: jwtMgr, Authn: composite, Denylist: denylist,
			Refresh: &authpg.RefreshRepo{Pool: pool}, RefreshTTL: cfg.JWTRefreshTTL,
			MFA: &authpg.MFARepo{Pool: pool}, Secrets: catalogSecrets,
			RequireSecretsKey: cfg.Env == "production",
		}
		billingSvc := &billingpg.Service{Pool: pool, Stripe: cfg.Stripe}
		notifySender := notifications.NewSenderFromConfig(cfg)
		notifyRepo := &notifypg.NotificationRepo{Pool: pool}
		notifications.AttachWebPushGoneHandler(notifySender, notifyRepo.DeleteWebPushByEndpoint)
		var identityMail auth.Mailer
		if cfg.Email.Configured() {
			identityMail = &smtpmail.Sender{
				Host: cfg.Email.SMTPHost, Port: cfg.Email.SMTPPort,
				Username: cfg.Email.SMTPUser, Password: cfg.Email.SMTPPassword, From: cfg.Email.From,
			}
		}
		identitySvc := &auth.IdentityService{
			Users: users, Passwords: users, Tokens: tokenRepo, Mail: identityMail, WebBase: cfg.WebBaseURL,
		}
		notifySvc := &notifypg.Service{Store: notifyRepo, Sender: notifySender}
		dispatchSvc := &dispatchpg.Service{Repo: &dispatchpg.JobRepo{Pool: pool}, Bus: outBus}
		dispatchOpsSvc := &dispatchopspg.Service{Pool: pool, Jobs: dispatchSvc, Log: log}
		gdprStore := &gdprpg.Store{Pool: pool}
		catalogSvc := &catalogpg.CatalogService{Repo: catalogRepo, SMS: notifySender.SMS, Commands: deviceCmds, Bus: outBus}
		var htmlMailer reportspg.HTMLMailer
		if smtp, ok := notifySender.Email.(*smtpmail.Sender); ok {
			htmlMailer = smtp
		}
		reportsSvc := &reportspg.Service{Pool: pool, Mailer: htmlMailer}
		ssoLogin := &auth.SsoLoginService{
			Connections:    &catalogpg.SsoLoginAdapter{Repo: catalogRepo},
			Users:          users,
			Provisioner:    users,
			Entitlements:   billingSvc,
			Auditor:        v1.CatalogAuditor{Catalog: catalogSvc},
			JWT:            jwtMgr,
			Refresh:        authSvc.Refresh,
			RefreshTTL:     cfg.JWTRefreshTTL,
			EntitlementSSO: billing.EntitlementSSO,
		}
		flagSvc := &flags.Service{Flags: &flagspg.FlagRepo{Pool: pool}}
		scimSvc := &scim.Service{Tokens: catalogRepo, Users: catalogSvc}
		deliveryRepo := &webhookspg.DeliveryRepo{Pool: pool}
		exportRepo := &exportspg.JobRepo{Pool: pool}
		bridge.OTA = catalogpg.OTAProgressAdapter{Catalog: catalogSvc}
		rtHub := realtime.NewHub()
		rtHub.Log = log
		deviceSvc := &devicespg.DeviceService{Repo: &devicespg.DeviceRepo{Pool: pool}, Mapper: mapper, Commands: deviceCmds}
		installSvc := &installationpg.Service{Pool: pool, Devices: deviceSvc, Storage: blobStore}
		inventorySvc := &inventorypg.Service{Pool: pool, Devices: deviceSvc}
		hardwareLifecycleSvc := &hardwarelifecyclepg.Service{Pool: pool}
		warrantySvc := &warrantypg.Service{Pool: pool, Devices: deviceSvc}
		supportSvc := &supportpg.Service{Pool: pool}
		vehicleSvc := &vehiclespg.VehicleService{Repo: &vehiclespg.VehicleRepo{Pool: pool}}
		rentalSvc := &rentalpg.Service{Pool: pool, Vehicles: vehicleSvc, Bus: outBus, Alerts: &alertspg.AlertRepo{Pool: pool}}
		schoolSvc := &schoolpg.Service{
			Pool: pool, Vehicles: vehicleSvc, Bus: outBus, Alerts: &alertspg.AlertRepo{Pool: pool},
			Positions: stateStore, Routing: router,
			Mail: identityMail, JWT: jwtMgr, Refresh: authSvc.Refresh, RefreshTTL: cfg.JWTRefreshTTL,
			WebBase: cfg.WebBaseURL, Billing: billingSvc,
		}
		authSvc.GuardianLookup = schoolSvc
		immobilizeSvc := &immobilizepg.Service{Pool: pool, Bus: outBus}
		branchesSvc := &branchespg.Service{Pool: pool}
		rolesSvc := &rolespg.Service{Pool: pool}
		maintenanceSvc := &maintenancepg.Service{Pool: pool, Log: log}
		driverComplianceSvc := &drivercompliancepg.Service{Pool: pool, Log: log}
		driverSafetySvc := &driversafetypg.Service{Pool: pool, Bus: outBus}
		coldChainSvc := &coldchainpg.Service{
			Pool: pool, Bus: outBus, Alerts: &alertspg.AlertRepo{Pool: pool},
		}
		constructionSvc := &constructionpg.Service{Pool: pool, Bus: outBus}
		trackingLinksSvc := &trackinglinkspg.Service{
			Pool: pool, Routing: router, GeometryCacheTTL: cfg.OSRM.GeometryTTL,
		}
		portalSvc := &portalpg.Service{Pool: pool}
		fieldServiceSvc := &fieldservicepg.Service{
			Pool: pool, Bus: outBus, Jobs: dispatchSvc, Links: trackingLinksSvc, Storage: blobStore, Portal: portalSvc,
		}
		wasteSvc := &wastepg.Service{Pool: pool, Bus: outBus, Alerts: &alertspg.AlertRepo{Pool: pool}}
		complianceFilingsSvc := &compliancefilingpg.Service{
			Pool:     pool,
			Exports:  exportRepo,
			Renderer: &exportspg.Renderer{Pool: pool},
		}
		complianceWorkspaceSvc := &complianceworkspacepg.Service{Pool: pool}
		governanceSvc := &governancepg.Service{Pool: pool}
		savedViewsSvc := &savedviewspg.Service{Pool: pool}
		retentionSvc := &retentionpg.Service{Pool: pool}
		if smtp, ok := notifySender.Email.(*smtpmail.Sender); ok {
			supportSvc.Mailer = smtp
			supportSvc.NotifyTo = cfg.Email.From
			maintenanceSvc.Mailer = smtp
			driverComplianceSvc.Mailer = smtp
		}
		var platformAuthSvc *platformauth.AppService
		var platformJWT *platformauth.JWTManager
		var platformAuditor *platformpg.AuditRepo
		var platformTenants *platformpg.TenantRepo
		var platformHealth *platformpg.HealthRepo
		if cfg.PlatformEnabled {
			platformJWT = platformauth.NewJWTManager(cfg.JWTSecret, cfg.PlatformAccessTTL)
			platformDenylist := &platformpg.DenylistRepo{Pool: pool}
			platformJWT.Denylist = platformDenylist
			platformAuthSvc = &platformauth.AppService{
				Operators:          &platformpg.OperatorRepo{Pool: pool},
				JWT:                platformJWT,
				Denylist:           platformDenylist,
				Refresh:            &platformpg.RefreshRepo{Pool: pool},
				RefreshTTL:         cfg.PlatformRefreshTTL,
				Secrets:            catalogSecrets,
				RequireSecretsKey:  cfg.Env == "production",
				DevLoginWithoutMFA: cfg.Env == "development",
			}
			platformAuditor = &platformpg.AuditRepo{Pool: pool}
			platformTenants = &platformpg.TenantRepo{Pool: pool}
			platformHealth = &platformpg.HealthRepo{Pool: pool}
		}
		apiDeps = v1.Dependencies{
			Auth:          composite,
			AuthSvc:       authSvc,
			Membership:    users,
			Orgs:          users,
			Fleets:        &fleetspg.FleetService{Repo: &fleetspg.FleetRepo{Pool: pool}},
			Vehicles:      vehicleSvc,
			VehicleStates: stateStore,
			Devices:       deviceSvc,
			Alerts:        &alertspg.AlertService{Repo: &alertspg.AlertRepo{Pool: pool}},
			Trips:         &tripspg.TripService{Repo: &tripspg.TripRepo{Pool: pool}},
			Geofences:     &geopg.GeofenceService{Repo: &geopg.GeofenceRepo{Pool: pool}},
			Analytics:     &analyticspg.AnalyticsService{Pool: pool},
			Reliability:   &reliabilitypg.Service{Pool: pool},
			TrackingLinks: trackingLinksSvc,
			Portal:        portalSvc,
			Onboarding:    &onboardingpg.Service{Pool: pool},
			Reports:       reportsSvc,
			FuelAnalytics: &fuelanalyticspg.Service{
				Pool: pool, Fuel: dispatchSvc, Storage: blobStore,
			},
			Installations:         installSvc,
			Inventory:             inventorySvc,
			HardwareLifecycle:     hardwareLifecycleSvc,
			Warranty:              warrantySvc,
			Support:               supportSvc,
			Rental:                rentalSvc,
			School:                schoolSvc,
			Immobilize:            immobilizeSvc,
			ColdChain:             coldChainSvc,
			Construction:          constructionSvc,
			FieldService:          fieldServiceSvc,
			Waste:                 wasteSvc,
			Pipeline:              pipeline,
			Branches:              branchesSvc,
			Roles:                 rolesSvc,
			Maintenance:           maintenanceSvc,
			DriverCompliance:      driverComplianceSvc,
			DriverSafety:          driverSafetySvc,
			ComplianceFilings:     complianceFilingsSvc,
			ComplianceWorkspace:   complianceWorkspaceSvc,
			Governance:            governanceSvc,
			DispatchOps:           dispatchOpsSvc,
			SavedViews:            savedViewsSvc,
			Retention:             retentionSvc,
			LocaleStore:           &authpg.LocaleRepo{Pool: pool},
			PublicTrackLimiter:    ratelimit.NewShared(pool, time.Minute, 60, "track:"),
			AuthLoginLimiter:      ratelimit.NewShared(pool, time.Minute, cfg.AuthLoginRatePerMin, "login:"),
			SchoolPosLimiter:      ratelimit.NewShared(pool, time.Minute, 60, "schoolpos:"),
			SignupEnabled:         cfg.SignupEnabled,
			AllowBillingPlanPatch: cfg.AllowBillingPlanPatch,
			AllowQueryAccessToken: cfg.AllowQueryAccessToken,
			SessionCookies:        cfg.SessionCookies,
			Metrics:               metrics,
			Signup: bootstrap.HTTPSignup(bootstrap.SignupDeps{
				Pool:                pool,
				Identity:            identitySvc,
				RequireVerification: cfg.Email.Configured(),
			}),
			Identity:         identitySvc,
			Env:              cfg.Env,
			WSAllowedOrigins: cfg.WSAllowedOrigins,
			ReadyCheck: func(ctx context.Context) error {
				return pool.Ping(ctx)
			},
			Positions:               stateStore,
			TripPlay:                &tripspg.Playback{Pool: pool, Positions: posStore, HotWindow: cfg.HistoryHotWindow},
			Catalog:                 catalogSvc,
			Dispatch:                dispatchSvc,
			Webhooks:                deliveryRepo,
			Exports:                 exportRepo,
			Notifications:           notifySvc,
			Billing:                 billingSvc,
			Gdpr:                    gdprStore,
			SsoLogin:                ssoLogin,
			Scim:                    scimSvc,
			Flags:                   flagSvc,
			Realtime:                rtHub,
			DLQ:                     &outbox.DLQStore{Pool: pool},
			Storage:                 blobStore,
			Idempotency:             &outbox.PoolIdempotency{Pool: pool},
			MaxImageBytes:           cfg.Storage.MaxImageBytes,
			MaxDocumentBytes:        cfg.Storage.MaxDocumentBytes,
			Routing:                 router,
			JobRouteCacheTTL:        cfg.OSRM.GeometryTTL,
			PlatformEnabled:         cfg.PlatformEnabled,
			PlatformAuth:            platformAuthSvc,
			PlatformAuthenticator:   platformJWT,
			PlatformLoginLimiter:    ratelimit.NewShared(pool, time.Minute, 5, "platform-login:"),
			PlatformIPAllowlist:     cfg.PlatformIPAllowlist,
			PlatformCORSOrigins:     cfg.PlatformCORSAllowedOrigins,
			PlatformAuditor:         platformAuditor,
			PlatformAuditLog:        platformAuditor,
			PlatformOperators:       &platformpg.OperatorRepo{Pool: pool},
			PlatformTenants:         platformTenants,
			PlatformHealth:          platformHealth,
			PlatformSupportSessions: &platformpg.SupportSessionRepo{Pool: pool},
			PlatformBootstrap: func(ctx context.Context, opts bootstrap.Options) (bootstrap.Result, error) {
				return bootstrap.CreateTenantAdmin(ctx, pool, opts)
			},
		}

		go rtHub.RunListen(ctx, pool)
		go (&webhookworker.DeliveryWorker{Store: deliveryRepo, Log: log}).Run(ctx)
		go (&exportworker.ExportWorker{
			Store:    exportRepo,
			Renderer: &exportspg.Renderer{Pool: pool},
			Log:      log,
		}).Run(ctx)
		go (&gdprworker.Worker{
			Store:     gdprStore,
			Processor: &gdprpg.Processor{Pool: pool, Storage: blobStore},
			Log:       log,
		}).Run(ctx)
		go (&otaworker.AckWorker{
			Catalog: catalogSvc,
			Timeout: cfg.OTA.AckTimeout,
			Log:     log,
		}).Run(ctx)
		go func() {
			t := time.NewTicker(5 * time.Minute)
			defer t.Stop()
			for {
				select {
				case <-ctx.Done():
					return
				case <-t.C:
					if _, err := reportsSvc.RunDue(ctx, time.Now().UTC()); err != nil {
						log.Warn("report scheduler", "err", err)
					}
				}
			}
		}()
		go func() {
			t := time.NewTicker(1 * time.Hour)
			defer t.Stop()
			for {
				select {
				case <-ctx.Done():
					return
				case <-t.C:
					if n, err := maintenanceSvc.RunDueReminders(ctx); err != nil {
						log.Warn("maintenance reminders", "err", err)
					} else if n > 0 {
						log.Info("maintenance reminders sent", "count", n)
					}
					if n, err := driverComplianceSvc.RunDueReminders(ctx); err != nil {
						log.Warn("driver expiry reminders", "err", err)
					} else if n > 0 {
						log.Info("driver expiry reminders sent", "count", n)
					}
					if n, err := coldChainSvc.RunDueCalibrations(ctx); err != nil {
						log.Warn("cold-chain calibration due", "err", err)
					} else if n > 0 {
						log.Info("cold-chain calibration due notified", "count", n)
					}
					if n, err := dispatchOpsSvc.RunDueSchedules(ctx); err != nil {
						log.Warn("dispatch recurring schedules", "err", err)
					} else if n > 0 {
						log.Info("dispatch recurring jobs materialized", "count", n)
					}
				}
			}
		}()
		if cfg.Traccar.APIToken != "" && cfg.Traccar.BackfillInterval > 0 {
			httpClient := traccar.NewHTTPCommandClient(cfg.Traccar.BaseURL, cfg.Traccar.APIToken)
			go (&traccar.BackfillWorker{
				Client:   httpClient,
				Bridge:   bridge,
				Interval: cfg.Traccar.BackfillInterval,
				Log:      log,
			}).Run(ctx)
		}
	}

	api := v1.NewHandler(apiDeps)
	mux := http.NewServeMux()
	mux.Handle("/", observ.HTTPHandler("ostoul-api", observ.HTTPMiddleware(metrics, httpx.CORS(cfg.CORSAllowedOrigins, api))))

	if cfg.MetricsAddr != "" {
		go func() {
			log.Info("ostoul-api metrics listening", "addr", cfg.MetricsAddr)
			if err := observ.ServeMetrics(ctx, cfg.MetricsAddr, metrics); err != nil {
				log.Error("metrics server failed", "err", err)
			}
		}()
	} else {
		log.Info("ostoul-api metrics disabled (set OSTOUL_METRICS_ADDR for private scrapes)")
	}

	srv := &http.Server{Addr: cfg.HTTPAddr, Handler: mux, ReadHeaderTimeout: 5 * time.Second}
	go func() {
		log.Info("ostoul-api listening", "addr", cfg.HTTPAddr, "env", cfg.Env, "store", cfg.Store)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Error("server failed", "err", err)
			os.Exit(1)
		}
	}()

	<-ctx.Done()
	shutdownCtx, cancelShutdown := context.WithTimeout(context.Background(), cfg.ShutdownGrace)
	defer cancelShutdown()
	_ = srv.Shutdown(shutdownCtx)
	log.Info("shutdown complete")
}
