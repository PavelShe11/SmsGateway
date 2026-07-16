package apperr

import "errors"

var (
	// Auth
	ErrOTPExpired     = errors.New("OTP code expired")
	ErrOTPInvalid     = errors.New("OTP code invalid")
	ErrOTPNotExpired  = errors.New("OTP code already sent and not expired")
	ErrSessionExpired = errors.New("session expired")

	// General
	ErrNotFound = errors.New("not found")

	// SMS
	ErrSmsNotFound       = errors.New("sms not found")
	ErrInvalidSmsStatus  = errors.New("invalid sms status transition")
	ErrNoDeviceAvailable = errors.New("no device available for sending")
	ErrInvalidSimID      = errors.New("invalid sim_id format")

	// ApiKey
	ErrApiKeyInactive = errors.New("api key is inactive")
)
