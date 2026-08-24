package platformcontrol

import "errors"

var (
	// ErrEmailExists is returned when bootstrap finds a duplicate operator email.
	ErrEmailExists = errors.New("platform operator email already exists")
	// ErrNotFound is returned when an operator id/email does not exist.
	ErrNotFound = errors.New("platform operator not found")
	// ErrDisabled is returned when an operator account is disabled.
	ErrDisabled = errors.New("platform operator disabled")
	// ErrInvalidCredentials is returned for failed platform login (generic).
	ErrInvalidCredentials = errors.New("invalid credentials")
)
