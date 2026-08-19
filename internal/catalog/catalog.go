package catalog

import (
	"context"
	"time"
)

type Driver struct {
	ID               string `json:"id"`
	TenantID         string `json:"tenantId"`
	Name             string `json:"name"`
	Status           string `json:"status"`
	VehiclePlate     string `json:"vehiclePlate"`
	Phone            string `json:"phone"`
	Email            string `json:"email,omitempty"`
	License          string `json:"license"`
	LicenseClass     string `json:"licenseClass,omitempty"`
	LicenseNumber    string `json:"licenseNumber,omitempty"`
	LicenseExpiry    string `json:"licenseExpiry,omitempty"`
	HireDate         string `json:"hireDate,omitempty"`
	EmployeeID       string `json:"employeeId,omitempty"`
	EmploymentStatus string `json:"employmentStatus,omitempty"`
	Notes            string `json:"notes,omitempty"`
	PhotoKey         string     `json:"-"`
	PhotoURL         string     `json:"photoUrl,omitempty"`
	// Safety is today's UTC daily score when present; null when no driver_score_daily row (IPC W4).
	Safety           *int       `json:"safety"`
	LastTrip         string     `json:"lastTrip"`
	BranchID         string     `json:"branchId,omitempty"`
	DeletedAt        *time.Time `json:"deletedAt,omitempty"`
}

type Asset struct {
	ID              string `json:"id"`
	TenantID        string `json:"tenantId"`
	Name            string `json:"name"`
	Type            string `json:"type"`
	Plate           string `json:"plate,omitempty"`
	AssignedVehicle string `json:"assignedVehicle,omitempty"`
	Site            string `json:"site"`
	Serial          string `json:"serial,omitempty"`
	Notes           string `json:"notes,omitempty"`
	PhotoKey        string `json:"-"`
	PhotoURL        string `json:"photoUrl,omitempty"`
	Status          string     `json:"status"`
	DeletedAt       *time.Time `json:"deletedAt,omitempty"`
}

type VehicleClass struct {
	ID           string `json:"id"`
	TenantID     string `json:"tenantId"`
	Name         string `json:"name"`
	Capacity     string `json:"capacity"`
	FuelType     string `json:"fuelType"`
	MarkerColor  string `json:"markerColor"`
	VehicleCount int    `json:"vehicleCount"`
}

type VehicleGroup struct {
	ID           string `json:"id"`
	TenantID     string `json:"tenantId"`
	Name         string `json:"name"`
	Parent       string `json:"parent,omitempty"`
	Manager      string `json:"manager"`
	VehicleCount int    `json:"vehicleCount"`
	Region       string `json:"region"`
}

type CoPair struct {
	ID            string `json:"id"`
	TenantID      string `json:"tenantId"`
	PrimaryDriver string `json:"primaryDriver"`
	CoDriver      string `json:"coDriver"`
	Vehicle       string `json:"vehicle"`
	EffectiveFrom string `json:"effectiveFrom"`
	EffectiveTo   string `json:"effectiveTo,omitempty"`
	Status        string `json:"status"`
}

type WorkOrder struct {
	ID                 string  `json:"id"`
	TenantID           string  `json:"tenantId"`
	Vehicle            string  `json:"vehicle"`
	Type               string  `json:"type"`
	Priority           string  `json:"priority"`
	Due                string  `json:"due"`
	Assignee           string  `json:"assignee"`
	Status             string  `json:"status"`
	Cost               string  `json:"cost"`
	OdometerDue        float64 `json:"odometerDue,omitempty"`
	MeterIntervalKm    float64 `json:"meterIntervalKm,omitempty"`
	EngineHoursDue     float64 `json:"engineHoursDue,omitempty"`
	MeterIntervalHours float64 `json:"meterIntervalHours,omitempty"`
	BlocksDispatch     bool       `json:"blocksDispatch,omitempty"`
	DeletedAt          *time.Time `json:"deletedAt,omitempty"`
}

type Site struct {
	ID              string  `json:"id"`
	TenantID        string  `json:"tenantId"`
	Name            string  `json:"name"`
	Type            string  `json:"type"`
	Address         string  `json:"address"`
	City            string  `json:"city"`
	Contact         string  `json:"contact"`
	VehiclesPresent int     `json:"vehiclesPresent"`
	Hours           string  `json:"hours"`
	X               float64 `json:"x"`
	Y               float64 `json:"y"`
	BranchID        string     `json:"branchId,omitempty"`
	DeletedAt       *time.Time `json:"deletedAt,omitempty"`
}

type ComplianceDoc struct {
	ID           string `json:"id"`
	TenantID     string `json:"tenantId"`
	Entity       string `json:"entity"`
	EntityID     string `json:"entityId,omitempty"`
	EntityType   string `json:"entityType"`
	Doc          string `json:"doc"`
	Expiry       string `json:"expiry"`
	Status       string `json:"status"`
	StorageKey   string `json:"-"`
	MimeType     string `json:"mimeType,omitempty"`
	SizeBytes    int64  `json:"sizeBytes,omitempty"`
	OriginalName string `json:"originalName,omitempty"`
	DownloadURL  string `json:"downloadUrl,omitempty"`
}

type IftaCrossing struct {
	ID        string `json:"id"`
	TenantID  string `json:"tenantId"`
	Plate     string `json:"plate"`
	FromJuris string `json:"fromJuris"`
	ToJuris   string `json:"toJuris"`
	Date      string `json:"date"`
	Odo       string `json:"odo"`
}

type Webhook struct {
	ID            string  `json:"id"`
	TenantID      string  `json:"tenantId"`
	Name          string  `json:"name"`
	Endpoint      string  `json:"endpoint"`
	Events        string  `json:"events"`
	Active        bool    `json:"active"`
	SuccessRate   float64 `json:"successRate"`
	LastDelivery  string  `json:"lastDelivery"`
	Deliveries    int     `json:"deliveries"`
	SigningSecret string  `json:"signingSecret,omitempty"` // shown once on create
}

type DeviceModel struct {
	ID             string `json:"id"`
	TenantID       string `json:"tenantId"`
	Name           string `json:"name"`
	Manufacturer   string `json:"manufacturer"`
	Protocol       string `json:"protocol"`
	Decoder        string `json:"decoder"`
	Capabilities   string `json:"capabilities"`
	FirmwareCompat string `json:"firmwareCompat"`
	// Catalogue depth (O9) — structured SKU metadata for installers/sales.
	CapCAN             bool   `json:"capCan"`
	CapFuelProbe       bool   `json:"capFuelProbe"`
	CapCamera          bool   `json:"capCamera"`
	CapTemp            bool   `json:"capTemp"`
	CapIO              bool   `json:"capIo"`
	CapBackupBattery   bool   `json:"capBackupBattery"`
	CapImmobilize      bool   `json:"capImmobilize"`
	Certifications     string `json:"certifications"`
	ProtocolNotes      string `json:"protocolNotes"`
	CompatibilityRules string `json:"compatibilityRules"` // JSON object as string; empty → {}
	// CatalogDepth: when true on create/update, apply depth fields (requires hardware_catalog).
	CatalogDepth bool `json:"catalogDepth,omitempty"`
}

type FirmwareRelease struct {
	ID       string `json:"id"`
	TenantID string `json:"tenantId"`
	Version  string `json:"version"`
	Model    string `json:"model"`
	Rollout  string `json:"rollout"`
	Size     string `json:"size"`
	Released string `json:"released"`
	Notes    string `json:"notes"`
}

type OtaCampaign struct {
	ID        string `json:"id"`
	TenantID  string `json:"tenantId"`
	Name      string `json:"name"`
	Model     string `json:"model"`
	Firmware  string `json:"firmware"`
	Targets   int    `json:"targets"`
	Progress  int    `json:"progress"`
	Success   int    `json:"success"`
	Failed    int    `json:"failed"`
	Status    string `json:"status"`
	CreatedBy string `json:"createdBy"`
}

// OtaDeviceStatus is per-device rollout state for a campaign.
type OtaDeviceStatus struct {
	DeviceID  string `json:"deviceId"`
	Serial    string `json:"serial"`
	State     string `json:"state"` // pending | sent | succeeded | failed | cancelled (legacy: updating|success)
	Message   string `json:"message,omitempty"`
	CommandID string `json:"commandId,omitempty"`
	UpdatedAt string `json:"updatedAt,omitempty"`
}

type OrgUser struct {
	ID         string `json:"id"`
	TenantID   string `json:"tenantId"`
	UserID     string `json:"userId,omitempty"`
	Name       string `json:"name"`
	Email      string `json:"email"`
	Role       string `json:"role"`
	Status     string `json:"status"`
	MFA        bool   `json:"mfa"`
	MFAEnabled bool   `json:"mfaEnabled"`
	LastActive string `json:"lastActive"`
}

type ApiKey struct {
	ID       string `json:"id"`
	TenantID string `json:"tenantId"`
	Name     string `json:"name"`
	Prefix   string `json:"prefix"`
	Scopes   string `json:"scopes"`
	Created  string `json:"created"`
	LastUsed string `json:"lastUsed"`
	Status   string `json:"status"`
	Secret   string `json:"secret,omitempty"`
}

type AuditEntry struct {
	ID       string `json:"id"`
	TenantID string `json:"tenantId"`
	Actor    string `json:"actor"`
	Action   string `json:"action"`
	Entity   string `json:"entity"`
	Time     string `json:"time"`
	IP       string `json:"ip"`
}

type FeatureFlag struct {
	ID         string `json:"id"`
	TenantID   string `json:"tenantId"`
	Name       string `json:"name"`
	Env        string `json:"env"`
	Enabled    bool   `json:"enabled"`
	RolloutPct int    `json:"rolloutPct"`
	Owner      string `json:"owner"`
	Updated    string `json:"updated"`
}

type GdprRequest struct {
	ID               string `json:"id"`
	TenantID         string `json:"tenantId"`
	Type             string `json:"type"`
	Subject          string `json:"subject"`
	Status           string `json:"status"`
	Requested        string `json:"requested"`
	Due              string `json:"due"`
	Error            string `json:"error,omitempty"`
	ResultSummary    string `json:"resultSummary,omitempty"`
	ProcessedAt      string `json:"processedAt,omitempty"`
	DownloadURL      string `json:"downloadUrl,omitempty"`
	ArtifactFileName string `json:"artifactFileName,omitempty"`
}

type SsoConnection struct {
	ID                  string `json:"id"`
	TenantID            string `json:"tenantId"`
	Name                string `json:"name"`
	Protocol            string `json:"protocol"`
	Status              string `json:"status"`
	Domain              string `json:"domain"`
	LastSync            string `json:"lastSync"`
	MetadataURL         string `json:"metadataUrl,omitempty"`
	ScimBaseURL         string `json:"scimBaseUrl,omitempty"`
	ClientID            string `json:"clientId,omitempty"`
	ClientSecret        string `json:"clientSecret,omitempty"`
	RedirectURI         string `json:"redirectUri,omitempty"`
	DefaultRole         string `json:"defaultRole,omitempty"`
	ScimTokenConfigured bool   `json:"scimTokenConfigured,omitempty"`
	ScimToken           string `json:"scimToken,omitempty"` // returned once on rotate
}

// DriverMessage is a dispatcher → driver note (log) or SMS attempt.
type DriverMessage struct {
	ID        string `json:"id"`
	TenantID  string `json:"tenantId"`
	DriverID  string `json:"driverId"`
	JobID     string `json:"jobId,omitempty"`
	Body      string `json:"body"`
	Channel   string `json:"channel"`             // log | sms
	Direction string `json:"direction,omitempty"` // to_driver | from_driver
	Status    string `json:"status"`              // recorded | queued | sent | failed
	CreatedBy string `json:"createdBy,omitempty"`
	CreatedAt string `json:"createdAt,omitempty"`
	ReadAt    string `json:"readAt,omitempty"`
}

type AlertRule struct {
	ID        string  `json:"id"`
	TenantID  string  `json:"tenantId"`
	Name      string  `json:"name"`
	RuleType  string  `json:"ruleType"`
	Threshold float64 `json:"threshold"`
	Active    bool    `json:"active"`
}

// DriverListFilter scopes driver list queries.
type DriverListFilter struct {
	BranchIDs      *[]string
	BranchID       string
	IncludeDeleted bool
}

// SiteListFilter scopes site list queries.
type SiteListFilter struct {
	BranchIDs      *[]string
	BranchID       string
	IncludeDeleted bool
}

// AssetListFilter scopes asset list queries.
type AssetListFilter struct {
	IncludeDeleted bool
}

// WorkOrderListFilter scopes work order list queries.
type WorkOrderListFilter struct {
	IncludeDeleted bool
}

// Service lists and mutates UI domain collections for Fleet Control.
type Service interface {
	ListDrivers(ctx context.Context, tenantID string) ([]Driver, error)
	ListDriversFiltered(ctx context.Context, tenantID string, branchIDs *[]string, branchID string) ([]Driver, error)
	ListDriversWithFilter(ctx context.Context, tenantID string, f DriverListFilter) ([]Driver, error)
	CreateDriver(ctx context.Context, tenantID string, d Driver) (Driver, error)
	GetDriver(ctx context.Context, tenantID, id string) (Driver, error)
	UpdateDriver(ctx context.Context, tenantID string, d Driver) (Driver, error)
	SoftDeleteDriver(ctx context.Context, tenantID, id string) error
	RestoreDriver(ctx context.Context, tenantID, id string) error
	AssignVehicle(ctx context.Context, tenantID, driverID, vehicleID string) (Driver, error)

	ListAssets(ctx context.Context, tenantID string) ([]Asset, error)
	ListAssetsWithFilter(ctx context.Context, tenantID string, f AssetListFilter) ([]Asset, error)
	CreateAsset(ctx context.Context, tenantID string, a Asset) (Asset, error)
	GetAsset(ctx context.Context, tenantID, id string) (Asset, error)
	UpdateAsset(ctx context.Context, tenantID string, a Asset) (Asset, error)
	DeleteAsset(ctx context.Context, tenantID, id string) error
	RestoreAsset(ctx context.Context, tenantID, id string) error

	ListVehicleClasses(ctx context.Context, tenantID string) ([]VehicleClass, error)
	CreateVehicleClass(ctx context.Context, tenantID string, c VehicleClass) (VehicleClass, error)
	UpdateVehicleClass(ctx context.Context, tenantID string, c VehicleClass) (VehicleClass, error)
	DeleteVehicleClass(ctx context.Context, tenantID, id string) error

	ListVehicleGroups(ctx context.Context, tenantID string) ([]VehicleGroup, error)
	CreateVehicleGroup(ctx context.Context, tenantID string, g VehicleGroup) (VehicleGroup, error)
	UpdateVehicleGroup(ctx context.Context, tenantID string, g VehicleGroup) (VehicleGroup, error)
	DeleteVehicleGroup(ctx context.Context, tenantID, id string) error

	ListCoPairs(ctx context.Context, tenantID string) ([]CoPair, error)
	CreateCoPair(ctx context.Context, tenantID string, p CoPair) (CoPair, error)
	UpdateCoPair(ctx context.Context, tenantID string, p CoPair) (CoPair, error)

	ListWorkOrders(ctx context.Context, tenantID string) ([]WorkOrder, error)
	ListWorkOrdersWithFilter(ctx context.Context, tenantID string, f WorkOrderListFilter) ([]WorkOrder, error)
	CreateWorkOrder(ctx context.Context, tenantID string, w WorkOrder) (WorkOrder, error)
	GetWorkOrder(ctx context.Context, tenantID, id string) (WorkOrder, error)
	UpdateWorkOrder(ctx context.Context, tenantID string, w WorkOrder) (WorkOrder, error)
	SoftDeleteWorkOrder(ctx context.Context, tenantID, id string) error
	RestoreWorkOrder(ctx context.Context, tenantID, id string) error

	ListSites(ctx context.Context, tenantID string) ([]Site, error)
	ListSitesFiltered(ctx context.Context, tenantID string, branchIDs *[]string, branchID string) ([]Site, error)
	ListSitesWithFilter(ctx context.Context, tenantID string, f SiteListFilter) ([]Site, error)
	CreateSite(ctx context.Context, tenantID string, s Site) (Site, error)
	GetSite(ctx context.Context, tenantID, id string) (Site, error)
	UpdateSite(ctx context.Context, tenantID string, s Site) (Site, error)
	DeleteSite(ctx context.Context, tenantID, id string) error
	RestoreSite(ctx context.Context, tenantID, id string) error

	ListComplianceDocs(ctx context.Context, tenantID string) ([]ComplianceDoc, error)
	GetComplianceDoc(ctx context.Context, tenantID, id string) (ComplianceDoc, error)
	CreateComplianceDoc(ctx context.Context, tenantID string, d ComplianceDoc) (ComplianceDoc, error)

	SetDriverPhotoKey(ctx context.Context, tenantID, id, photoKey string) (Driver, error)
	SetAssetPhotoKey(ctx context.Context, tenantID, id, photoKey string) (Asset, error)

	ListIftaCrossings(ctx context.Context, tenantID string) ([]IftaCrossing, error)

	ListWebhooks(ctx context.Context, tenantID string) ([]Webhook, error)
	CreateWebhook(ctx context.Context, tenantID string, w Webhook) (Webhook, error)
	GetWebhook(ctx context.Context, tenantID, id string) (Webhook, error)
	UpdateWebhook(ctx context.Context, tenantID string, w Webhook) (Webhook, error)
	DeleteWebhook(ctx context.Context, tenantID, id string) error

	ListDeviceModels(ctx context.Context, tenantID string) ([]DeviceModel, error)
	CreateDeviceModel(ctx context.Context, tenantID string, m DeviceModel) (DeviceModel, error)
	UpdateDeviceModel(ctx context.Context, tenantID string, m DeviceModel) (DeviceModel, error)
	DeleteDeviceModel(ctx context.Context, tenantID, id string) error

	ListFirmware(ctx context.Context, tenantID string) ([]FirmwareRelease, error)
	CreateFirmware(ctx context.Context, tenantID string, f FirmwareRelease) (FirmwareRelease, error)

	ListOtaCampaigns(ctx context.Context, tenantID string) ([]OtaCampaign, error)
	CreateOtaCampaign(ctx context.Context, tenantID string, c OtaCampaign) (OtaCampaign, error)
	GetOtaCampaign(ctx context.Context, tenantID, id string) (OtaCampaign, error)
	ListOtaCampaignDevices(ctx context.Context, tenantID, campaignID string) ([]OtaDeviceStatus, error)
	SetOtaDeviceState(ctx context.Context, tenantID, campaignID, deviceID, state, message string) error
	StartOtaCampaign(ctx context.Context, tenantID, id string) (OtaCampaign, error)
	PauseOtaCampaign(ctx context.Context, tenantID, id string) (OtaCampaign, error)
	ResumeOtaCampaign(ctx context.Context, tenantID, id string) (OtaCampaign, error)
	CancelOtaCampaign(ctx context.Context, tenantID, id string) (OtaCampaign, error)
	RetryFailedOtaCampaign(ctx context.Context, tenantID, id string) (OtaCampaign, error)
	DuplicateOtaCampaign(ctx context.Context, tenantID, id string) (OtaCampaign, error)
	// Ack paths used by Traccar webhook + OTA timeout worker.
	AckOtaCommandResult(ctx context.Context, tenantID, deviceID, result string) error
	AckOtaReportedFirmware(ctx context.Context, tenantID, deviceID, version string) error
	FailStaleOtaDevices(ctx context.Context, olderThan time.Duration) (int, error)

	ListOrgUsers(ctx context.Context, tenantID string) ([]OrgUser, error)
	GetOrgUser(ctx context.Context, tenantID, id string) (OrgUser, error)
	CreateOrgUser(ctx context.Context, tenantID string, u OrgUser) (OrgUser, error)
	UpdateOrgUser(ctx context.Context, tenantID string, u OrgUser) (OrgUser, error)

	ListApiKeys(ctx context.Context, tenantID string) ([]ApiKey, error)
	CreateApiKey(ctx context.Context, tenantID string, k ApiKey) (ApiKey, error)
	RotateApiKey(ctx context.Context, tenantID, id string) (ApiKey, error)
	RevokeApiKey(ctx context.Context, tenantID, id string) (ApiKey, error)

	ListAudit(ctx context.Context, tenantID string) ([]AuditEntry, error)
	ListAuditByActions(ctx context.Context, tenantID string, actions []string, limit int) ([]AuditEntry, error)
	ListImportAudit(ctx context.Context, tenantID string, limit int) ([]AuditEntry, error)
	InsertAudit(ctx context.Context, tenantID string, e AuditEntry) (AuditEntry, error)

	ListFeatureFlags(ctx context.Context, tenantID string) ([]FeatureFlag, error)
	CreateFeatureFlag(ctx context.Context, tenantID string, f FeatureFlag) (FeatureFlag, error)
	UpdateFeatureFlag(ctx context.Context, tenantID string, f FeatureFlag) (FeatureFlag, error)
	DeleteFeatureFlag(ctx context.Context, tenantID, id string) error

	ListGdprRequests(ctx context.Context, tenantID string) ([]GdprRequest, error)
	CreateGdprRequest(ctx context.Context, tenantID string, g GdprRequest) (GdprRequest, error)

	ListSsoConnections(ctx context.Context, tenantID string) ([]SsoConnection, error)
	CreateSsoConnection(ctx context.Context, tenantID string, s SsoConnection) (SsoConnection, error)
	UpdateSsoConnection(ctx context.Context, tenantID string, s SsoConnection) (SsoConnection, error)
	DeleteSsoConnection(ctx context.Context, tenantID, id string) error
	TestSsoConnection(ctx context.Context, tenantID, id string) (map[string]any, error)
	SyncSsoConnection(ctx context.Context, tenantID, id string) (map[string]any, error)
	RotateScimToken(ctx context.Context, tenantID, id, scimBaseURL string) (SsoConnection, error)

	ListDriverMessages(ctx context.Context, tenantID, driverID string) ([]DriverMessage, error)
	CreateDriverMessage(ctx context.Context, tenantID string, m DriverMessage) (DriverMessage, error)
	MarkDriverMessageRead(ctx context.Context, tenantID, messageID string) error

	ListAlertRules(ctx context.Context, tenantID string) ([]AlertRule, error)
	CreateAlertRule(ctx context.Context, tenantID string, r AlertRule) (AlertRule, error)
	UpdateAlertRule(ctx context.Context, tenantID string, r AlertRule) (AlertRule, error)
	DeleteAlertRule(ctx context.Context, tenantID, id string) error
}
