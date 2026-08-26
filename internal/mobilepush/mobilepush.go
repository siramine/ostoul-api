// Package mobilepush stores and delivers native FCM/APNs notifications for Ostoul apps.
package mobilepush

import (
	"context"
	"log/slog"
	"strings"
)

// Canonical app_id values (D10).
const (
	AppFleetManager  = "fleet_manager"
	AppOstoulDriver  = "ostoul_driver"
	AppSchoolParent  = "school_parent"
	AppOstoulInstall = "ostoul_install"
)

// Subject types on mobile_push_tokens.
const (
	SubjectUser     = "user"
	SubjectDriver   = "driver_user"
	SubjectGuardian = "guardian"
)

const (
	PlatformIOS     = "ios"
	PlatformAndroid = "android"
)

// DeviceToken is a registered device endpoint (provider-agnostic).
type DeviceToken struct {
	Platform string
	Token    string
	AppID    string
}

// ValidOrgAppID reports whether appID may be registered on /auth/me/push-tokens.
func ValidOrgAppID(appID string) bool {
	switch strings.TrimSpace(appID) {
	case AppFleetManager, AppOstoulDriver, AppOstoulInstall:
		return true
	default:
		return false
	}
}

// ValidAppID reports whether appID is one of the four store apps.
func ValidAppID(appID string) bool {
	switch strings.TrimSpace(appID) {
	case AppFleetManager, AppOstoulDriver, AppSchoolParent, AppOstoulInstall:
		return true
	default:
		return false
	}
}

// SubjectForOrgApp maps an org app registration to subject_type.
// ostoul_driver uses driver_user so school fan-out (ListDriverUserIDs) matches.
func SubjectForOrgApp(appID string) string {
	if appID == AppOstoulDriver {
		return SubjectDriver
	}
	return SubjectUser
}

// Sender delivers push notifications. No-op implementations must return nil.
type Sender interface {
	Send(ctx context.Context, tokens []DeviceToken, title, body string, data map[string]string) error
}

// NoopSender logs intents without delivering (dev / unset credentials).
type NoopSender struct {
	Log *slog.Logger
}

func (n *NoopSender) Send(_ context.Context, tokens []DeviceToken, title, body string, data map[string]string) error {
	if n != nil && n.Log != nil {
		n.Log.Debug("mobile push noop", "tokens", len(tokens), "title", title, "body", body, "data", data)
	}
	return nil
}

// Multi routes android → FCM and ios → APNs. Missing providers are skipped (no hard fail).
type Multi struct {
	FCM  Sender
	APNs Sender
	Log  *slog.Logger
}

func (m *Multi) Send(ctx context.Context, tokens []DeviceToken, title, body string, data map[string]string) error {
	if len(tokens) == 0 {
		return nil
	}
	var android, ios []DeviceToken
	for _, t := range tokens {
		switch strings.ToLower(strings.TrimSpace(t.Platform)) {
		case PlatformAndroid:
			android = append(android, t)
		case PlatformIOS:
			ios = append(ios, t)
		default:
			if m != nil && m.Log != nil {
				m.Log.Warn("mobile push skip unknown platform", "platform", t.Platform)
			}
		}
	}
	if len(android) > 0 {
		if m.FCM != nil {
			if err := m.FCM.Send(ctx, android, title, body, data); err != nil && m.Log != nil {
				m.Log.Warn("fcm send", "err", err, "tokens", len(android))
			}
		} else if m.Log != nil {
			m.Log.Debug("fcm unset; skip", "tokens", len(android), "title", title)
		}
	}
	if len(ios) > 0 {
		if m.APNs != nil {
			if err := m.APNs.Send(ctx, ios, title, body, data); err != nil && m.Log != nil {
				m.Log.Warn("apns send", "err", err, "tokens", len(ios))
			}
		} else if m.Log != nil {
			m.Log.Debug("apns unset; skip", "tokens", len(ios), "title", title)
		}
	}
	return nil
}
