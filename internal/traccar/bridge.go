// Package traccar is the ONLY place that speaks Traccar's wire format.
// Domain packages depend on Ostoul telemetry / devices interfaces, never this package.
package traccar

import (
	"context"
	"fmt"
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
	ServerTime   time.Time      `json:"serverTime"`
	DeviceTime   time.Time      `json:"deviceTime"`
	FixTime      time.Time      `json:"fixTime"`
	Valid        bool           `json:"valid"`
	Latitude     float64        `json:"latitude"`
	Longitude    float64        `json:"longitude"`
	Altitude     float64        `json:"altitude"`
	Speed        float64        `json:"speed"` // knots in classic Traccar; normalize in Normalizer
	Course       float64        `json:"course"`
	Attributes   map[string]any `json:"attributes"`
}

// RawDeviceEvent is a connection / status event from Traccar.
type RawDeviceEvent struct {
	DeviceID  int64     `json:"deviceId"`
	Status    string    `json:"status"` // online|offline
	EventTime time.Time `json:"eventTime"`
}

// Normalizer converts Traccar payloads into Ostoul telemetry.
type Normalizer interface {
	Position(ctx context.Context, raw RawPosition, mapping devices.Mapping) (telemetry.Position, error)
}

// CommandClient sends device commands back to Traccar when needed.
// Domain code should call a devices.CommandPort that wraps this — not Traccar directly.
type CommandClient interface {
	SendCommand(ctx context.Context, traccarDeviceID string, commandType string, attrs map[string]any) error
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
}

// OnPosition handles an inbound Traccar position event.
func (b *Bridge) OnPosition(ctx context.Context, raw RawPosition) error {
	m, err := b.Mapper.OstoulID(ctx, itoa(raw.DeviceID))
	if err != nil {
		return err
	}
	pos, err := b.Normalizer.Position(ctx, raw, m)
	if err != nil {
		return err
	}
	return b.Pipeline.HandlePosition(ctx, pos)
}

// OnDeviceEvent handles online/offline from Traccar.
func (b *Bridge) OnDeviceEvent(ctx context.Context, raw RawDeviceEvent) error {
	m, err := b.Mapper.OstoulID(ctx, itoa(raw.DeviceID))
	if err != nil {
		return err
	}
	online := raw.Status == "online"
	at := raw.EventTime
	if at.IsZero() {
		at = time.Now().UTC()
	}
	return b.Pipeline.HandleDevicePresence(ctx, m.TenantID, m.OstoulDeviceID, online, at)
}

// DispatchCommand is the outbound path: Ostoul → Traccar → device.
func (b *Bridge) DispatchCommand(ctx context.Context, ostoulDeviceID, commandType string, attrs map[string]any) error {
	if b.Commands == nil {
		return fmt.Errorf("traccar api token not configured")
	}
	m, err := b.Mapper.TraccarID(ctx, ostoulDeviceID)
	if err != nil {
		return err
	}
	return b.Commands.SendCommand(ctx, m.TraccarDeviceID, commandType, attrs)
}

func itoa(n int64) string {
	// tiny helper to avoid strconv import noise in scaffolding docs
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
