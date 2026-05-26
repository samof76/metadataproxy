package config

import (
	"os"
	"testing"
)

func TestLoadDefaults(t *testing.T) {
	// Clear any env vars that might interfere
	os.Unsetenv("PORT")
	os.Unsetenv("HOST")
	os.Unsetenv("MOCK_API")

	cfg := Load()

	if cfg.Port != 8000 {
		t.Errorf("expected port 8000, got %d", cfg.Port)
	}
	if cfg.Host != "0.0.0.0" {
		t.Errorf("expected host 0.0.0.0, got %s", cfg.Host)
	}
	if cfg.MockAPI {
		t.Error("expected MockAPI false by default")
	}
	if cfg.MockedInstanceID != "mockedid" {
		t.Errorf("expected mockedid, got %s", cfg.MockedInstanceID)
	}
	if cfg.RoleExpirationThreshold != 15 {
		t.Errorf("expected threshold 15, got %d", cfg.RoleExpirationThreshold)
	}
}

func TestLoadFromEnv(t *testing.T) {
	t.Setenv("PORT", "9090")
	t.Setenv("MOCK_API", "true")
	t.Setenv("MOCKED_INSTANCE_ID", "test123")
	t.Setenv("AWS_ACCOUNT_MAP", `{"dev":"111111111111"}`)

	cfg := Load()

	if cfg.Port != 9090 {
		t.Errorf("expected port 9090, got %d", cfg.Port)
	}
	if !cfg.MockAPI {
		t.Error("expected MockAPI true")
	}
	if cfg.MockedInstanceID != "test123" {
		t.Errorf("expected test123, got %s", cfg.MockedInstanceID)
	}
	if cfg.AWSAccountMap["dev"] != "111111111111" {
		t.Errorf("expected account map entry, got %v", cfg.AWSAccountMap)
	}
}

func TestBoolEnvFalseValues(t *testing.T) {
	for _, val := range []string{"False", "false", "0"} {
		t.Setenv("TEST_BOOL", val)
		if boolEnv("TEST_BOOL", true) {
			t.Errorf("expected false for value %q", val)
		}
	}
}
