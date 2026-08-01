package notifications

import "errors"

var (
	// ErrSMSNotConfigured is returned when channel=sms but no SMS provider is wired.
	ErrSMSNotConfigured = errors.New("sms provider not configured")
	// ErrSMSNoPhone is returned when the driver has no phone number.
	ErrSMSNoPhone = errors.New("driver phone required for sms")
)
