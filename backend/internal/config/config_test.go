package config

import "testing"

func TestLoadAppConfig_SetsNonEmptyInstanceID(t *testing.T) {
	cfg := loadAppConfig()

	if cfg.InstanceID == "" {
		t.Fatal("expected non-empty InstanceID")
	}
}
