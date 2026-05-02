package apperr

import "errors"

var (
	// Auth
	ErrOTPExpired     = errors.New("OTP code expired")
	ErrOTPInvalid     = errors.New("OTP code invalid")
	ErrSessionExpired = errors.New("session expired")

	// General
	ErrNotFound = errors.New("not found")
)
