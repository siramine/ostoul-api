package mobilepush

import (
	"crypto/ecdsa"
	"crypto/rsa"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"log/slog"
	"os"
	"strings"

	"github.com/ostoul/ostoul-api/internal/platform/config"
)

// NewSenderFromConfig builds a Multi sender. Unset providers → skip that platform (no-op honesty).
func NewSenderFromConfig(cfg config.Config, log *slog.Logger) Sender {
	m := &Multi{Log: log}
	if fcm, err := newFCMFromConfig(cfg.MobilePush); err != nil {
		if log != nil {
			log.Warn("mobile push fcm disabled", "err", err)
		}
	} else if fcm != nil {
		m.FCM = fcm
		if log != nil {
			log.Info("mobile push fcm enabled", "project", cfg.MobilePush.FCMProjectID)
		}
	}
	if apns, err := newAPNsFromConfig(cfg.MobilePush); err != nil {
		if log != nil {
			log.Warn("mobile push apns disabled", "err", err)
		}
	} else if apns != nil {
		m.APNs = apns
		if log != nil {
			log.Info("mobile push apns enabled", "production", cfg.MobilePush.APNsProduction)
		}
	}
	if m.FCM == nil && m.APNs == nil {
		return &NoopSender{Log: log}
	}
	return m
}

func newFCMFromConfig(c config.MobilePushConfig) (*FCMSender, error) {
	raw := strings.TrimSpace(c.FCMCredentialsJSON)
	if raw == "" && strings.TrimSpace(c.FCMCredentialsFile) != "" {
		b, err := os.ReadFile(c.FCMCredentialsFile)
		if err != nil {
			return nil, err
		}
		raw = string(b)
	}
	if raw == "" {
		return nil, nil
	}
	var sa struct {
		ProjectID   string `json:"project_id"`
		ClientEmail string `json:"client_email"`
		PrivateKey  string `json:"private_key"`
	}
	if err := json.Unmarshal([]byte(raw), &sa); err != nil {
		return nil, fmt.Errorf("fcm credentials json: %w", err)
	}
	project := strings.TrimSpace(c.FCMProjectID)
	if project == "" {
		project = strings.TrimSpace(sa.ProjectID)
	}
	key, err := parseRSAPrivateKey(sa.PrivateKey)
	if err != nil {
		return nil, err
	}
	if project == "" || strings.TrimSpace(sa.ClientEmail) == "" {
		return nil, fmt.Errorf("fcm: project_id and client_email required")
	}
	return &FCMSender{
		ProjectID:   project,
		ClientEmail: strings.TrimSpace(sa.ClientEmail),
		PrivateKey:  key,
	}, nil
}

func newAPNsFromConfig(c config.MobilePushConfig) (*APNsSender, error) {
	pemBytes := strings.TrimSpace(c.APNsKeyPEM)
	if pemBytes == "" && strings.TrimSpace(c.APNsKeyFile) != "" {
		b, err := os.ReadFile(c.APNsKeyFile)
		if err != nil {
			return nil, err
		}
		pemBytes = string(b)
	}
	if pemBytes == "" || strings.TrimSpace(c.APNsKeyID) == "" || strings.TrimSpace(c.APNsTeamID) == "" {
		return nil, nil
	}
	key, err := parseECPrivateKey(pemBytes)
	if err != nil {
		return nil, err
	}
	topics := map[string]string{
		AppFleetManager:  firstNonEmpty(c.APNsTopicFleetManager, "ma.ostoul.fleet"),
		AppOstoulDriver:  firstNonEmpty(c.APNsTopicOstoulDriver, "ma.ostoul.driver"),
		AppSchoolParent:  firstNonEmpty(c.APNsTopicSchoolParent, "ma.ostoul.guardian"),
		AppOstoulInstall: firstNonEmpty(c.APNsTopicOstoulInstall, "ma.ostoul.install"),
	}
	return &APNsSender{
		KeyID:      strings.TrimSpace(c.APNsKeyID),
		TeamID:     strings.TrimSpace(c.APNsTeamID),
		Key:        key,
		Production: c.APNsProduction,
		Topics:     topics,
	}, nil
}

func parseRSAPrivateKey(pemStr string) (*rsa.PrivateKey, error) {
	block, _ := pem.Decode([]byte(pemStr))
	if block == nil {
		return nil, fmt.Errorf("fcm: invalid private_key pem")
	}
	if key, err := x509.ParsePKCS8PrivateKey(block.Bytes); err == nil {
		rk, ok := key.(*rsa.PrivateKey)
		if !ok {
			return nil, fmt.Errorf("fcm: not rsa private key")
		}
		return rk, nil
	}
	return x509.ParsePKCS1PrivateKey(block.Bytes)
}

func parseECPrivateKey(pemStr string) (*ecdsa.PrivateKey, error) {
	block, _ := pem.Decode([]byte(pemStr))
	if block == nil {
		return nil, fmt.Errorf("apns: invalid key pem")
	}
	if key, err := x509.ParsePKCS8PrivateKey(block.Bytes); err == nil {
		ek, ok := key.(*ecdsa.PrivateKey)
		if !ok {
			return nil, fmt.Errorf("apns: not ecdsa private key")
		}
		return ek, nil
	}
	return x509.ParseECPrivateKey(block.Bytes)
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}
