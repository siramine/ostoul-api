package school

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"time"
)

const (
	// AttrSourceMobileDriver is set on phone-GPS positions (Pipeline Producer stays "ingestion").
	AttrSourceMobileDriver = "mobile_driver"
	// HybridTrackerPreferWindow: when position_source=hybrid, demote phone fixes if a
	// hardware tracker reported within this window and is at least as fresh (D3).
	HybridTrackerPreferWindow = 30 * time.Second
)

// DriverPositionInput is one phone GPS fix from the Driver app.
type DriverPositionInput struct {
	Lat            float64    `json:"lat"`
	Lng            float64    `json:"lng"`
	RecordedAt     *time.Time `json:"recordedAt"`
	SpeedKmh       *float64   `json:"speedKmh"`
	Heading        *float64   `json:"heading"`
	AltitudeM      *float64   `json:"altitudeM"`
	AccuracyM      *float64   `json:"accuracyM"`
	IdempotencyKey string     `json:"idempotencyKey"`
}

// DriverPositionsInput is POST …/runs/{id}/positions body.
type DriverPositionsInput struct {
	Positions []DriverPositionInput `json:"positions"`
}

// DriverPositionsResult is the ingest response.
type DriverPositionsResult struct {
	Accepted  int    `json:"accepted"`
	Demoted   int    `json:"demoted"`
	DeviceID  string `json:"deviceId"`
	VehicleID string `json:"vehicleId"`
}

// MobileDriverIMEI returns the synthetic IMEI for a phone-tracked vehicle.
func MobileDriverIMEI(vehicleID string) string {
	return "MOBILE-" + strings.TrimSpace(vehicleID)
}

// PositionIDFromIdempotencyKey builds a stable Position.ID for offline retry.
// Scheme: pos_ + hex(sha256(tenantID + "|" + key))[:22]
func PositionIDFromIdempotencyKey(tenantID, key string) string {
	sum := sha256.Sum256([]byte(strings.TrimSpace(tenantID) + "|" + strings.TrimSpace(key)))
	return "pos_" + hex.EncodeToString(sum[:])[:22]
}

// PhoneTrackingAllowed reports whether driver position POSTs are permitted.
func PhoneTrackingAllowed(positionSource string) bool {
	src := NormalizePositionSource(positionSource)
	if src == "" {
		src = PositionSourceHybrid
	}
	return src == PositionSourcePhone || src == PositionSourceHybrid
}

// ShouldDemotePhoneFix implements hybrid prefer-fresher-tracker (D3).
// Demote when a hardware tracker last message is within HybridTrackerPreferWindow of now
// and is not older than the phone recordedAt.
func ShouldDemotePhoneFix(trackerLastMessageAt, phoneRecordedAt, now time.Time) bool {
	if trackerLastMessageAt.IsZero() {
		return false
	}
	if now.IsZero() {
		now = time.Now().UTC()
	}
	if now.Sub(trackerLastMessageAt) > HybridTrackerPreferWindow {
		return false
	}
	if phoneRecordedAt.IsZero() {
		return true
	}
	return !trackerLastMessageAt.Before(phoneRecordedAt)
}
