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
	// ErrDBUnavailable — БД не ответила: выполнить запрос сейчас нельзя. Ставит слой postgres
	// по признакам драйвера (postgres.WrapUnavailable).
	ErrDBUnavailable = errors.New("database unavailable")

	// SMS
	ErrSmsNotFound       = errors.New("sms not found")
	ErrInvalidSmsStatus  = errors.New("invalid sms status transition")
	ErrNoDeviceAvailable = errors.New("no device available for sending")
	ErrInvalidSimID      = errors.New("invalid sim_id format")
	ErrSmsAlreadyHanded  = errors.New("sms already handed to device and cannot be canceled")
	// ErrFromPhoneNumberConflict/ErrFromPhoneNumberNotFound — from_phone_number это
	// альтернативный способ адресации к sim_id (§0), взаимоисключающий с requested_device_id
	// и requested_sim_id.
	ErrFromPhoneNumberConflict = errors.New("from_phone_number cannot be combined with requested_device_id or requested_sim_id")
	ErrFromPhoneNumberNotFound = errors.New("no SIM found with the given from_phone_number")

	// ApiKey
	ErrApiKeyInactive = errors.New("api key is inactive")

	// User
	ErrInvalidUnbindStrategy   = errors.New("invalid unbind strategy")
	ErrInvalidBalancerStrategy = errors.New("invalid balancer strategy")

	// Device
	ErrDeviceBoundToAnotherAccount = errors.New("device is bound to another account")
	ErrDeviceNotOwned              = errors.New("device not found or not bound to this account")
	ErrInvalidQueueCapacity        = errors.New("queue_capacity must be between 1 and 200")
	ErrInvalidBalancerWeight       = errors.New("balancer_weight must be between 1 and 100")

	// Sim
	ErrSimNotOwned    = errors.New("sim not found or not bound to this account")
	ErrSimNotOnDevice = errors.New("sim is not installed in the specified device")

	// Webhook
	ErrWebhookNotFound     = errors.New("webhook not found")
	ErrWebhookURLTaken     = errors.New("webhook with this url already exists")
	ErrWebhookNotVerified  = errors.New("webhook url is not verified")
	ErrWebhookLimitReached = errors.New("webhook limit reached")
	ErrWebhookInvalidURL   = errors.New("webhook url must be a valid https url")
	ErrWebhookUnknownEvent = errors.New("unknown webhook event")
	ErrWebhookNoEvents     = errors.New("at least one event must be selected")
)
