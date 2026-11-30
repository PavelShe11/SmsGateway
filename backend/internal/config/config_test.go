package config

import (
	"testing"
	"time"
)

func TestWebhookBatchSizeCanExceedTwenty(t *testing.T) {
	t.Setenv("WEBHOOK_SIGNING_KEY", "test")
	t.Setenv("WEBHOOK_BATCH_SIZE", "75")
	if got := loadWebhookConfig().BatchSize; got != 75 {
		t.Fatalf("batch size = %d, want 75", got)
	}
}

func TestDispatchConfigFromEnvironment(t *testing.T) {
	t.Setenv("DISPATCH_WORKER_COUNT", "7")
	t.Setenv("DISPATCH_POLL_INTERVAL", "250ms")
	t.Setenv("DISPATCH_LEASE_DURATION", "2m")
	got := loadDispatchConfig()
	if got.WorkerCount != 7 || got.PollInterval != 250*time.Millisecond || got.LeaseDuration != 2*time.Minute {
		t.Fatalf("unexpected dispatch configuration: %+v", got)
	}
}

func TestLoadAppConfig_SetsNonEmptyInstanceID(t *testing.T) {
	cfg := loadAppConfig()

	if cfg.InstanceID == "" {
		t.Fatal("expected non-empty InstanceID")
	}
}

// Id инстанса обязан меняться от запуска к запуску: с общим id pg_cron считал бы
// перезапущенный процесс прежним и не снимал онлайн с его устройств.
func TestLoadAppConfig_InstanceIDIsUniquePerRun(t *testing.T) {
	a, b := loadAppConfig().InstanceID, loadAppConfig().InstanceID

	if a == b {
		t.Fatalf("expected a different instance id on each load, got %q twice", a)
	}
}

func TestLoadRateLimitConfig_Defaults(t *testing.T) {
	cfg := loadRateLimitConfig()

	if cfg.IPRPS != 200 || cfg.IPBurst != 400 || cfg.AuthRPS != 1 || cfg.AuthBurst != 5 ||
		cfg.UserRPS != 20 || cfg.UserBurst != 40 {
		t.Fatalf("unexpected defaults: %+v", cfg)
	}
}

func TestLoadRateLimitConfig_ReadsEnvOverrides(t *testing.T) {
	t.Setenv("RATE_LIMIT_IP_RPS", "99")
	t.Setenv("RATE_LIMIT_USER_BURST", "7")

	cfg := loadRateLimitConfig()

	if cfg.IPRPS != 99 {
		t.Errorf("IPRPS = %v, want 99", cfg.IPRPS)
	}
	if cfg.UserBurst != 7 {
		t.Errorf("UserBurst = %v, want 7", cfg.UserBurst)
	}
}

func TestLoadHTTPConfig_TrustedProxiesDefaultToPrivateNetworks(t *testing.T) {
	t.Setenv("API_URL", "http://localhost/api")

	got := loadHTTPConfig().TrustedProxies

	if len(got) != 5 || got[0] != "10.0.0.0/8" || got[4] != "::1/128" {
		t.Fatalf("unexpected defaults: %v", got)
	}
}

func TestLoadHTTPConfig_TrustedProxiesFromEnv(t *testing.T) {
	t.Setenv("API_URL", "http://localhost/api")
	t.Setenv("TRUSTED_PROXIES", " 203.0.113.0/24 , ,198.51.100.7")

	got := loadHTTPConfig().TrustedProxies

	if len(got) != 2 || got[0] != "203.0.113.0/24" || got[1] != "198.51.100.7" {
		t.Fatalf("got %v, want [203.0.113.0/24 198.51.100.7]", got)
	}
}
