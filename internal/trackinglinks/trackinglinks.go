package trackinglinks

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"math"
	"strings"
	"time"
)

const (
	DefaultVisibilityHours = 72
	DefaultPrecisionM      = 200
	MaxVisibilityHours     = 24 * 14
	MinPrecisionM          = 50
	MaxPrecisionM          = 1000
)

// Link is a shareable tracking token metadata (never includes raw token after create).
type Link struct {
	ID                  string     `json:"id"`
	TenantID            string     `json:"tenantId"`
	JobID               string     `json:"jobId"`
	CreatedBy           string     `json:"createdBy,omitempty"`
	CreatedAt           time.Time  `json:"createdAt"`
	ExpiresAt           time.Time  `json:"expiresAt"`
	RevokedAt           *time.Time `json:"revokedAt,omitempty"`
	VisibilityHours     int        `json:"visibilityHours"`
	LocationPrecisionM  int        `json:"locationPrecisionM"`
	ShowPOD             bool       `json:"showPod"`
	ShowVehicleApprox   bool       `json:"showVehicleApprox"`
	Label               string     `json:"label,omitempty"`
	URLPath             string     `json:"urlPath,omitempty"`
	Token               string     `json:"token,omitempty"` // only on create response
}

// CreateInput configures a new tracking link.
type CreateInput struct {
	VisibilityHours    int
	LocationPrecisionM int
	ShowPOD            *bool
	ShowVehicleApprox  *bool
	Label              string
	ExpiresAt          *time.Time
}

// PublicStop is a customer-safe stop snapshot.
type PublicStop struct {
	Seq         int        `json:"seq"`
	Kind        string     `json:"kind"`
	Address     string     `json:"address,omitempty"`
	Status      string     `json:"status"`
	EtaAt       *time.Time `json:"etaAt,omitempty"`
	WindowEnd   *time.Time `json:"windowEnd,omitempty"`
	CompletedAt *time.Time `json:"completedAt,omitempty"`
	HasPOD      bool       `json:"hasPod,omitempty"`
}

// PublicVehicleApprox is a precision-snapped location.
type PublicVehicleApprox struct {
	Lat       float64   `json:"lat"`
	Lng       float64   `json:"lng"`
	UpdatedAt time.Time `json:"updatedAt"`
}

// PublicBranding is org white-label fields for the customer tracking portal (FS2 / D10).
type PublicBranding struct {
	ReportHeader string `json:"reportHeader,omitempty"`
	ReportFooter string `json:"reportFooter,omitempty"`
	HasLogo      bool   `json:"hasLogo,omitempty"`
	// LogoURL is a token-scoped public path when HasLogo is true.
	LogoURL string `json:"logoUrl,omitempty"`
}

// PublicView is the unauthenticated tracking page payload.
type PublicView struct {
	TenantName   string               `json:"tenantName"`
	Reference    string               `json:"reference"`
	CustomerName string               `json:"customerName,omitempty"`
	Status       string               `json:"status"`
	DelayNotice  string               `json:"delayNotice,omitempty"`
	ETAEarliest  *time.Time           `json:"etaEarliest,omitempty"`
	ETALatest    *time.Time           `json:"etaLatest,omitempty"`
	Stops        []PublicStop         `json:"stops"`
	Vehicle      *PublicVehicleApprox `json:"vehicle,omitempty"`
	PODAvailable bool                 `json:"podAvailable"`
	ExpiresAt    time.Time            `json:"expiresAt"`
	Branding     *PublicBranding      `json:"branding,omitempty"`
	// LocaleDefault is tenant portal default locale (en|fr|ar) for first visit.
	LocaleDefault string `json:"localeDefault,omitempty"`

	// RouteGeometry is OSRM free-flow [[lng,lat],…] snapped to LocationPrecisionM (R2 public).
	// Omitted when routing off, Match/Route failure, or fewer than 2 waypoints.
	RouteGeometry [][]float64 `json:"routeGeometry,omitempty"`
	// RouteSource is "osrm" when RouteGeometry is present.
	RouteSource string `json:"routeSource,omitempty"`
	// FreeFlow is true when RouteGeometry is present (honesty: not traffic-aware).
	FreeFlow bool `json:"freeFlow,omitempty"`
}

// TenantAnalytics is a share-open rollup over tracking_link_views (COMP-13).
type TenantAnalytics struct {
	Days         int                    `json:"days"`
	AsOf         time.Time              `json:"asOf"`
	Opens        int                    `json:"opens"`
	LinksOpened  int                    `json:"linksOpened"`
	LinksActive  int                    `json:"linksActive"`
	TopJobs      []TenantAnalyticsJob   `json:"topJobs"`
	Honesty      string                 `json:"honesty"`
}

// TenantAnalyticsJob is one top job by open count.
type TenantAnalyticsJob struct {
	JobID     string `json:"jobId"`
	Reference string `json:"reference,omitempty"`
	Opens     int    `json:"opens"`
}

// JobAnalytics is per-link open stats for one job.
type JobAnalytics struct {
	JobID string              `json:"jobId"`
	Links []JobAnalyticsLink  `json:"links"`
}

// JobAnalyticsLink is open stats for one tracking link.
type JobAnalyticsLink struct {
	LinkID       string     `json:"linkId"`
	Label        string     `json:"label,omitempty"`
	CreatedAt    time.Time  `json:"createdAt"`
	ExpiresAt    time.Time  `json:"expiresAt"`
	RevokedAt    *time.Time `json:"revokedAt,omitempty"`
	Opens        int        `json:"opens"`
	LastViewedAt *time.Time `json:"lastViewedAt,omitempty"`
}

// Service is the tracking-links application boundary.
type Service interface {
	Create(ctx context.Context, tenantID, jobID, actorID string, in CreateInput) (Link, error)
	List(ctx context.Context, tenantID, jobID string) ([]Link, error)
	Revoke(ctx context.Context, tenantID, linkID string) (Link, error)
	PublicView(ctx context.Context, rawToken string) (PublicView, error)
	PublicPOD(ctx context.Context, rawToken, stopSeqKind string) (objectKey string, contentType string, err error)
	// PublicLogo returns the org logo object key for an active tracking token (empty key = no logo).
	PublicLogo(ctx context.Context, rawToken string) (objectKey string, err error)
	TenantAnalytics(ctx context.Context, tenantID string, days int) (TenantAnalytics, error)
	JobAnalytics(ctx context.Context, tenantID, jobID string) (JobAnalytics, error)
}

// HashToken returns hex SHA-256 of the raw token.
func HashToken(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}

// NewRawToken returns a URL-safe high-entropy token.
func NewRawToken() (string, error) {
	var b [32]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	return strings.TrimRight(base64.RawURLEncoding.EncodeToString(b[:]), "="), nil
}

// SnapCoordinate grids lat/lng to approximately precisionM meters.
func SnapCoordinate(lat, lng float64, precisionM int) (float64, float64) {
	if precisionM < MinPrecisionM {
		precisionM = MinPrecisionM
	}
	if precisionM > MaxPrecisionM {
		precisionM = MaxPrecisionM
	}
	// meters per degree latitude ≈ 111_320
	latStep := float64(precisionM) / 111320.0
	if latStep <= 0 {
		return lat, lng
	}
	snappedLat := math.Round(lat/latStep) * latStep
	cos := math.Cos(snappedLat * math.Pi / 180)
	if cos < 0.1 {
		cos = 0.1
	}
	lngStep := float64(precisionM) / (111320.0 * cos)
	if lngStep <= 0 {
		return snappedLat, lng
	}
	return snappedLat, math.Round(lng/lngStep) * lngStep
}

// NormalizeCreate applies defaults and clamps.
func NormalizeCreate(in CreateInput, now time.Time) CreateInput {
	if in.VisibilityHours <= 0 {
		in.VisibilityHours = DefaultVisibilityHours
	}
	if in.VisibilityHours > MaxVisibilityHours {
		in.VisibilityHours = MaxVisibilityHours
	}
	if in.LocationPrecisionM <= 0 {
		in.LocationPrecisionM = DefaultPrecisionM
	}
	if in.LocationPrecisionM < MinPrecisionM {
		in.LocationPrecisionM = MinPrecisionM
	}
	if in.LocationPrecisionM > MaxPrecisionM {
		in.LocationPrecisionM = MaxPrecisionM
	}
	if in.ExpiresAt == nil {
		exp := now.Add(time.Duration(in.VisibilityHours) * time.Hour)
		in.ExpiresAt = &exp
	}
	return in
}
