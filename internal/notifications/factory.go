package notifications

import (
	"context"

	"github.com/ostoul/ostoul-api/internal/notifications/smtpmail"
	"github.com/ostoul/ostoul-api/internal/notifications/twilio"
	"github.com/ostoul/ostoul-api/internal/notifications/webpush"
	"github.com/ostoul/ostoul-api/internal/platform/config"
)

// NewSenderFromConfig builds a MultiSender from process config.
// Unset providers leave the corresponding dialer nil.
func NewSenderFromConfig(cfg config.Config) *MultiSender {
	m := &MultiSender{}
	if cfg.Email.Configured() {
		m.Email = &smtpmail.Sender{
			Host:     cfg.Email.SMTPHost,
			Port:     cfg.Email.SMTPPort,
			Username: cfg.Email.SMTPUser,
			Password: cfg.Email.SMTPPassword,
			From:     cfg.Email.From,
		}
	}
	if cfg.SMS.Configured() {
		m.SMS = &twilio.Sender{
			AccountSID: cfg.SMS.TwilioAccountSID,
			AuthToken:  cfg.SMS.TwilioAuthToken,
			From:       cfg.SMS.From,
		}
	}
	if cfg.WebPush.Configured() {
		m.WebPush = &webpush.Sender{
			VAPIDPublic:  cfg.WebPush.PublicKey,
			VAPIDPrivate: cfg.WebPush.PrivateKey,
			Subject:      cfg.WebPush.Subject,
		}
	}
	return m
}

// AttachWebPushGoneHandler prunes 404/410 subscriptions when the VAPID sender is live.
func AttachWebPushGoneHandler(m *MultiSender, prune func(ctx context.Context, endpoint string) error) {
	if m == nil || prune == nil {
		return
	}
	if s, ok := m.WebPush.(*webpush.Sender); ok && s != nil {
		s.OnGone = func(ctx context.Context, endpoint string) {
			_ = prune(ctx, endpoint)
		}
	}
}
