package config

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestLoadReadsTomlConfig(t *testing.T) {
	clearConfigEnvironment(t)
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

[Log]
Format = "json"
Level = "warn"
GCPProjectID = "my-project"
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
	if cfg.Log.Format != "json" || cfg.Log.Level != "warn" || cfg.Log.GCPProjectID != "my-project" {
		t.Fatalf("Log = %+v, want json/warn/my-project", cfg.Log)
	}
}

func TestLoadDefaultsLogToAutoInfo(t *testing.T) {
	clearConfigEnvironment(t)
	configPath := writeConfig(t, `
[Database]
TursoConnectionString = "file:test.db"
`)

	cfg, err := Load(configPath)
	if err != nil {
		t.Fatalf("load config: %v", err)
	}
	if cfg.Log.Format != "auto" {
		t.Fatalf("Log.Format = %q, want auto", cfg.Log.Format)
	}
	if cfg.Log.Level != "info" {
		t.Fatalf("Log.Level = %q, want info", cfg.Log.Level)
	}
}

func TestLoadRejectsUnknownLogFormat(t *testing.T) {
	clearConfigEnvironment(t)
	t.Setenv("LOG_FORMAT", "xml")

	configPath := writeConfig(t, `
[Database]
TursoConnectionString = "file:test.db"
`)

	_, err := Load(configPath)
	if err == nil {
		t.Fatal("expected validation error, got nil")
	}
	if !strings.Contains(err.Error(), "Log.Format") {
		t.Fatalf("error = %q, want Log.Format message", err)
	}
}

func TestLoadUsesEnvironmentOverride(t *testing.T) {
	clearConfigEnvironment(t)
	t.Setenv("ENVIRONMENT", ProductionEnvironment)
	t.Setenv("LOG_FORMAT", "text")
	t.Setenv("TURSO_CONNECTION_STRING", "file:override.db")

	configPath := writeConfig(t, `
[App]
Environment = "dev"

[Log]
Format = "json"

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
	if cfg.Log.Format != "text" {
		t.Fatalf("Log.Format = %q, want text", cfg.Log.Format)
	}
	if cfg.Database.TursoConnectionString != "file:override.db" {
		t.Fatalf("TursoConnectionString = %q, want file:override.db", cfg.Database.TursoConnectionString)
	}
}

func TestLoadRejectsMissingDatabaseConnectionString(t *testing.T) {
	clearConfigEnvironment(t)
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

// clearConfigEnvironment unsets configuration overrides and restores the
// original environment after the test. Derive names from the config tags so
// new settings are isolated too. Like t.Setenv, this cannot be used in parallel tests.
func clearConfigEnvironment(t *testing.T) {
	t.Helper()
	var clearStruct func(reflect.Type)
	clearStruct = func(typ reflect.Type) {
		for i := 0; i < typ.NumField(); i++ {
			field := typ.Field(i)
			if field.Type.Kind() == reflect.Struct {
				clearStruct(field.Type)
			}
			for _, name := range strings.Split(field.Tag.Get("env"), ",") {
				if name == "" {
					continue
				}
				// Setenv registers restoration and guards against parallel use.
				// Unset rather than leave an empty value, which is also an override.
				t.Setenv(name, "")
				if err := os.Unsetenv(name); err != nil {
					t.Fatalf("unset %s: %v", name, err)
				}
			}
		}
	}
	clearStruct(reflect.TypeOf(Config{}))
}

func writeConfig(t *testing.T, contents string) string {
	t.Helper()

	configPath := filepath.Join(t.TempDir(), "config.toml")
	if err := os.WriteFile(configPath, []byte(contents), 0o600); err != nil {
		t.Fatalf("write config: %v", err)
	}

	return configPath
}
