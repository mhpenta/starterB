package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLoadReadsTomlConfig(t *testing.T) {
	configPath := writeConfig(t, `
[Server]
Port = "9090"
EnableHTTPS = true
HTTPSPort = "9443"
AllowedCorsURLs = ["http://localhost:3000", "https://example.com"]
TaskTimeOutInSeconds = 42
ReadTimeoutInSeconds = 15
WriteTimeoutInSeconds = 60
IdleTimeoutInSeconds = 90
RateLimitRequestsPerSecond = 25
RateLimitBurst = 50
ServerDomain = "example.com"

[App]
Environment = "prod"

[Database]
TursoConnectionString = "libsql://example.turso.io?authToken=test-token"
`)

	cfg, err := Load(configPath)
	if err != nil {
		t.Fatalf("load config: %v", err)
	}

	if cfg.App.Environment != ProductionEnvironment {
		t.Fatalf("Environment = %q, want %q", cfg.App.Environment, ProductionEnvironment)
	}
	if cfg.Server.Port != "9090" {
		t.Fatalf("Port = %q, want 9090", cfg.Server.Port)
	}
	if !cfg.Server.EnableHTTPS {
		t.Fatal("EnableHTTPS = false, want true")
	}
	if cfg.Server.HTTPSPort != "9443" {
		t.Fatalf("HTTPSPort = %q, want 9443", cfg.Server.HTTPSPort)
	}
	if len(cfg.Server.AllowedCorsURLs) != 2 {
		t.Fatalf("AllowedCorsURLs length = %d, want 2", len(cfg.Server.AllowedCorsURLs))
	}
	if cfg.Server.TaskTimeOutInSeconds != 42 {
		t.Fatalf("TaskTimeOutInSeconds = %d, want 42", cfg.Server.TaskTimeOutInSeconds)
	}
	if cfg.Server.ReadTimeoutInSeconds != 15 {
		t.Fatalf("ReadTimeoutInSeconds = %d, want 15", cfg.Server.ReadTimeoutInSeconds)
	}
	if cfg.Server.WriteTimeoutInSeconds != 60 {
		t.Fatalf("WriteTimeoutInSeconds = %d, want 60", cfg.Server.WriteTimeoutInSeconds)
	}
	if cfg.Server.IdleTimeoutInSeconds != 90 {
		t.Fatalf("IdleTimeoutInSeconds = %d, want 90", cfg.Server.IdleTimeoutInSeconds)
	}
	if cfg.Server.RateLimitRequestsPerSecond != 25 {
		t.Fatalf("RateLimitRequestsPerSecond = %v, want 25", cfg.Server.RateLimitRequestsPerSecond)
	}
	if cfg.Server.RateLimitBurst != 50 {
		t.Fatalf("RateLimitBurst = %d, want 50", cfg.Server.RateLimitBurst)
	}
	if cfg.Server.ServerDomain != "example.com" {
		t.Fatalf("ServerDomain = %q, want example.com", cfg.Server.ServerDomain)
	}
	if cfg.Database.TursoConnectionString == "" {
		t.Fatal("TursoConnectionString is empty")
	}
}

func TestLoadUsesEnvironmentOverride(t *testing.T) {
	t.Setenv("ENVIRONMENT", ProductionEnvironment)

	configPath := writeConfig(t, `
[App]
Environment = "dev"

[Database]
TursoConnectionString = "file:test.db"
`)

	cfg, err := Load(configPath)
	if err != nil {
		t.Fatalf("load config: %v", err)
	}

	if cfg.App.Environment != ProductionEnvironment {
		t.Fatalf("Environment = %q, want %q", cfg.App.Environment, ProductionEnvironment)
	}
}

func TestLoadRejectsMissingDatabaseConnectionString(t *testing.T) {
	configPath := writeConfig(t, `
[Server]
Port = "8080"
TaskTimeOutInSeconds = 30
ReadTimeoutInSeconds = 15
WriteTimeoutInSeconds = 35
IdleTimeoutInSeconds = 60
RateLimitRequestsPerSecond = 20
RateLimitBurst = 40
`)

	_, err := Load(configPath)
	if err == nil {
		t.Fatal("expected validation error, got nil")
	}
	if !strings.Contains(err.Error(), "Database.TursoConnectionString is required") {
		t.Fatalf("error = %q, want missing database message", err)
	}
}

func writeConfig(t *testing.T, contents string) string {
	t.Helper()

	configPath := filepath.Join(t.TempDir(), "config.toml")
	if err := os.WriteFile(configPath, []byte(contents), 0o600); err != nil {
		t.Fatalf("write config: %v", err)
	}

	return configPath
}
