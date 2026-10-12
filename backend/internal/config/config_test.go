package config

import "testing"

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

	if cfg.IPRPS != 20 || cfg.IPBurst != 40 || cfg.UserRPS != 5 || cfg.UserBurst != 10 {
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
