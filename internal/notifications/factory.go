package notifications

import (
	"github.com/ostoul/ostoul-api/internal/notifications/smtpmail"
	"github.com/ostoul/ostoul-api/internal/notifications/twilio"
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
	return m
}
