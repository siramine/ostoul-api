// Package traccar is the ONLY place that speaks Traccar's wire format.
// Domain packages depend on Ostoul telemetry / devices interfaces, never this package.
package traccar

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/ostoul/ostoul-api/internal/devices"
	"github.com/ostoul/ostoul-api/internal/ingestion"
	"github.com/ostoul/ostoul-api/internal/telemetry"
)

// RawPosition is a Traccar-shaped payload (webhook / event bridge).
// Fields intentionally mirror common Traccar JSON, not Ostoul DTOs.
type RawPosition struct {
	ID           int64          `json:"id"`
	DeviceID     int64          `json:"deviceId"`
	Protocol     string         `json:"protocol"`
	ServerTime   TraccarTime    `json:"serverTime"`
	DeviceTime   TraccarTime    `json:"deviceTime"`
	FixTime      TraccarTime    `json:"fixTime"`
	Valid        bool           `json:"valid"`
	Latitude     float64        `json:"latitude"`
	Longitude    float64        `json:"longitude"`
	Altitude     float64        `json:"altitude"`
	Speed        float64        `json:"speed"` // knots in classic Traccar; normalize in Normalizer
	Course       float64        `json:"course"`
	Attributes   map[string]any `json:"attributes"`
}

// RawDeviceEvent is a connection / status event from Traccar (Ostoul slim envelope).
type RawDeviceEvent struct {
	DeviceID  int64       `json:"deviceId"`
	Status    string      `json:"status"` // online|offline
	EventTime TraccarTime `json:"eventTime"`
}

// Normalizer converts Traccar payloads into Ostoul telemetry.
type Normalizer interface {
	Position(ctx context.Context, raw RawPosition, mapping devices.Mapping) (telemetry.Position, error)
}

// CommandClient sends device commands back to Traccar when needed.
// Domain code should call a devices.CommandPort that wraps this — not Traccar directly.
// Returns the Traccar command id when the API includes one (may be empty).
type CommandClient interface {
	SendCommand(ctx context.Context, traccarDeviceID string, commandType string, attrs map[string]any) (commandID string, err error)
}

// DeviceClient manages Traccar device records (infra only).
type DeviceClient interface {
	EnsureDevice(ctx context.Context, uniqueID, name string) (traccarDeviceID string, err error)
}

// Bridge receives Traccar events, maps IDs, normalizes, and feeds the ingestion pipeline.
type Bridge struct {
	Mapper     devices.Mapper
	Normalizer Normalizer
	Pipeline   *ingestion.Pipeline
	Commands   CommandClient
	// OTA is optional; when set, commandResult + firmware hints update campaigns.
	OTA OTAProgress
}

// OTAProgress receives Traccar ack signals for OTA campaigns (wired at composition root).
type OTAProgress interface {
	OnCommandResult(ctx context.Context, tenantID, ostoulDeviceID, result string) error
	OnReportedFirmware(ctx context.Context, tenantID, ostoulDeviceID, version string) error
}

// OnPosition handles an inbound Traccar position event.
func (b *Bridge) OnPosition(ctx context.Context, raw RawPosition) error {
	return b.OnPositions(ctx, []RawPosition{raw})
}

// OnPositions maps/normalizes many Traccar fixes and persists them in one pipeline batch.
func (b *Bridge) OnPositions(ctx context.Context, raws []RawPosition) error {
	if len(raws) == 0 {
		return nil
	}
	type otaHint struct {
		tenantID, deviceID, version string
	}
	positions := make([]telemetry.Position, 0, len(raws))
	var otaHints []otaHint
	for i := range raws {
		raw := raws[i]
		m, err := b.Mapper.OstoulID(ctx, itoa(raw.DeviceID))
		if err != nil {
			return err
		}
		pos, err := b.Normalizer.Position(ctx, raw, m)
		if err != nil {
			return err
		}
		positions = append(positions, pos)
		if b.OTA != nil {
			if ver := firmwareFromAttrs(raw.Attributes); ver != "" {
				otaHints = append(otaHints, otaHint{m.TenantID, m.OstoulDeviceID, ver})
			}
		}
	}
	if err := b.Pipeline.HandlePositions(ctx, positions); err != nil {
		return err
	}
	for _, h := range otaHints {
		_ = b.OTA.OnReportedFirmware(ctx, h.tenantID, h.deviceID, h.version)
	}
	return nil
}

// OnCommandResult handles Traccar commandResult events for OTA ack.
func (b *Bridge) OnCommandResult(ctx context.Context, traccarDeviceID, result string) error {
	if b.OTA == nil {
		return nil
	}
	m, err := b.Mapper.OstoulID(ctx, traccarDeviceID)
	if err != nil {
		return err
	}
	return b.OTA.OnCommandResult(ctx, m.TenantID, m.OstoulDeviceID, result)
}

func firmwareFromAttrs(attrs map[string]any) string {
	if attrs == nil {
		return ""
	}
	for _, key := range []string{"version", "firmware", "fw", "firmwareVersion"} {
		if v, ok := attrs[key]; ok {
			switch t := v.(type) {
			case string:
				if s := strings.TrimSpace(t); s != "" {
					return s
				}
			case float64:
				return fmt.Sprintf("%v", t)
			case json.Number:
				return t.String()
			}
		}
	}
	return ""
}

// OnDeviceEvent handles online/offline from Traccar.
func (b *Bridge) OnDeviceEvent(ctx context.Context, raw RawDeviceEvent) error {
	m, err := b.Mapper.OstoulID(ctx, itoa(raw.DeviceID))
	if err != nil {
		return err
	}
	online := raw.Status == "online"
	at := raw.EventTime.Time
	if at.IsZero() {
		at = time.Now().UTC()
	}
	return b.Pipeline.HandleDevicePresence(ctx, m.TenantID, m.OstoulDeviceID, online, at)
}

// DispatchCommand is the outbound path: Ostoul → Traccar → device.
func (b *Bridge) DispatchCommand(ctx context.Context, ostoulDeviceID, commandType string, attrs map[string]any) (string, error) {
	if b.Commands == nil {
		return "", fmt.Errorf("traccar api token not configured")
	}
	m, err := b.Mapper.TraccarID(ctx, ostoulDeviceID)
	if err != nil {
		return "", err
	}
	return b.Commands.SendCommand(ctx, m.TraccarDeviceID, commandType, attrs)
}

func itoa(n int64) string {
	const digits = "0123456789"
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var buf [20]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = digits[n%10]
		n /= 10
	}
	if neg {
		i--
		buf[i] = '-'
	}
	return string(buf[i:])
}
