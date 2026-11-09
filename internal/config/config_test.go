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

[MCP]
Name = "example-service"
Title = "Example Service"
Description = "Example MCP service"
Version = "2.3.4"
WebsiteURL = "https://example.com"

[Database]
TursoConnectionString = "libsql://example.turso.io?authToken=test-token"

[Log]
Format = "json"
Level = "warn"
GCPProjectID = "my-project"
`)

	cfg, err := Load(configPath, ModeWeb)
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
	wantMCP := MCP{
		Name: "example-service", Title: "Example Service", Description: "Example MCP service",
		Version: "2.3.4", WebsiteURL: "https://example.com",
	}
	if cfg.MCP != wantMCP {
		t.Fatalf("MCP = %+v, want %+v", cfg.MCP, wantMCP)
	}
}

func TestLoadDefaults(t *testing.T) {
	clearConfigEnvironment(t)
	configPath := writeConfig(t, `
[Database]
TursoConnectionString = "file:test.db"
`)

	cfg, err := Load(configPath, ModeWeb)
	if err != nil {
		t.Fatalf("load config: %v", err)
	}
	if cfg.Log.Format != "auto" {
		t.Fatalf("Log.Format = %q, want auto", cfg.Log.Format)
	}
	if cfg.Log.Level != "info" {
		t.Fatalf("Log.Level = %q, want info", cfg.Log.Level)
	}
	// Development-only behavior must be opted into, never defaulted into.
	if cfg.App.Environment != ProductionEnvironment {
		t.Fatalf("Environment = %q, want %q by default", cfg.App.Environment, ProductionEnvironment)
	}
	if cfg.Server.ShutdownTimeoutInSeconds != 8 {
		t.Fatalf("ShutdownTimeoutInSeconds = %d, want 8", cfg.Server.ShutdownTimeoutInSeconds)
	}
	wantMCP := MCP{
		Name: "starter-b", Title: "Starter B", Description: "A production-minded Go starter with HTTP and MCP transports",
		Version: "0.1.0", WebsiteURL: "https://github.com/mhpenta/starterB",
	}
	if cfg.MCP != wantMCP {
		t.Fatalf("MCP = %+v, want defaults %+v", cfg.MCP, wantMCP)
	}
}

func TestLoadRejectsUnknownLogFormat(t *testing.T) {
	clearConfigEnvironment(t)
	t.Setenv("LOG_FORMAT", "xml")

	configPath := writeConfig(t, `
[Database]
TursoConnectionString = "file:test.db"
`)

	_, err := Load(configPath, ModeWeb)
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
	t.Setenv("MCP_NAME", "custom-service")
	t.Setenv("MCP_TITLE", "Custom Service")
	t.Setenv("MCP_DESCRIPTION", "Custom MCP service")
	t.Setenv("MCP_VERSION", "3.2.1")
	t.Setenv("MCP_WEBSITE_URL", "https://custom.example.com")

	configPath := writeConfig(t, `
[App]
Environment = "dev"

[MCP]
Name = "example-service"
Title = "Example Service"
Description = "Example MCP service"
Version = "2.3.4"
WebsiteURL = "https://example.com"

[Log]
Format = "json"

[Database]
TursoConnectionString = "file:test.db"
`)

	cfg, err := Load(configPath, ModeWeb)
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
	wantMCP := MCP{
		Name: "custom-service", Title: "Custom Service", Description: "Custom MCP service",
		Version: "3.2.1", WebsiteURL: "https://custom.example.com",
	}
	if cfg.MCP != wantMCP {
		t.Fatalf("MCP = %+v, want environment overrides %+v", cfg.MCP, wantMCP)
	}
}

func TestLoadRejectsBlankMCPIdentity(t *testing.T) {
	for _, field := range []struct{ env, name string }{
		{"MCP_NAME", "Name"},
		{"MCP_VERSION", "Version"},
	} {
		for _, value := range []string{"", "   "} {
			t.Run(field.name+"="+value, func(t *testing.T) {
				clearConfigEnvironment(t)
				t.Setenv(field.env, value)
				configPath := writeConfig(t, "[Database]\nTursoConnectionString = \"file:test.db\"\n")
				_, err := Load(configPath, ModeMCP)
				if err == nil || !strings.Contains(err.Error(), "MCP."+field.name+" is required") {
					t.Fatalf("error = %v, want missing MCP.%s message", err, field.name)
				}
			})
		}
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

	_, err := Load(configPath, ModeWeb)
	if err == nil {
		t.Fatal("expected validation error, got nil")
	}
	if !strings.Contains(err.Error(), "Database.TursoConnectionString is required") {
		t.Fatalf("error = %q, want missing database message", err)
	}
}

func TestLoadValidatesSelectedMode(t *testing.T) {
	for _, tc := range []struct {
		name                  string
		mode                  Mode
		env, value, wantError string
	}{
		{"MCP ignores web HTTPS", ModeMCP, "ENABLE_HTTPS", "true", ""},
		{"web validates HTTPS", ModeWeb, "ENABLE_HTTPS", "true", "Server.ServerDomain"},
		{"MCP ignores web timeout", ModeMCP, "WRITE_TIMEOUT_IN_SECONDS", "1", ""},
		{"web validates timeout", ModeWeb, "WRITE_TIMEOUT_IN_SECONDS", "1", "Server.WriteTimeoutInSeconds"},
		{"web ignores MCP identity", ModeWeb, "MCP_NAME", "", ""},
		{"MCP validates identity", ModeMCP, "MCP_NAME", "", "MCP.Name"},
		{"web ignores MCP version", ModeWeb, "MCP_VERSION", "", ""},
		{"MCP validates version", ModeMCP, "MCP_VERSION", "", "MCP.Version"},
		{"MCP validates logging", ModeMCP, "LOG_FORMAT", "invalid", "Log.Format"},
		{"MCP validates database", ModeMCP, "TURSO_CONNECTION_STRING", "", "Database.TursoConnectionString"},
		{"web validates shutdown timeout", ModeWeb, "SHUTDOWN_TIMEOUT_IN_SECONDS", "0", "Server.ShutdownTimeoutInSeconds"},
		{"MCP validates shutdown timeout", ModeMCP, "SHUTDOWN_TIMEOUT_IN_SECONDS", "0", "Server.ShutdownTimeoutInSeconds"},
		{"unknown mode", Mode("other"), "LOG_FORMAT", "text", "unsupported server mode"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			clearConfigEnvironment(t)
			t.Setenv(tc.env, tc.value)
			path := writeConfig(t, "[Database]\nTursoConnectionString = \"file:test.db\"\n")
			_, err := Load(path, tc.mode)
			if tc.wantError == "" {
				if err != nil {
					t.Fatal(err)
				}
			} else if err == nil || !strings.Contains(err.Error(), tc.wantError) {
				t.Fatalf("error = %v, want %s", err, tc.wantError)
			}
		})
	}
}

func TestMCPInheritsAppIdentityWithOverrides(t *testing.T) {
	clearConfigEnvironment(t)
	t.Setenv("APP_NAME", "renamed-service")
	t.Setenv("APP_TITLE", "Renamed Service")
	t.Setenv("MCP_TITLE", "Tools")
	t.Setenv("MCP_WEBSITE_URL", "")
	path := writeConfig(t, `
[Database]
TursoConnectionString = "file:test.db"
[App]
Name = "file-service"
Title = "File Service"
Description = "Shared description"
Version = "2.3.4"
WebsiteURL = "https://example.com/docs"
BackgroundInformation = "Shared background"
[MCP]
Description = "Tool description"
`)
	cfg, err := Load(path, ModeMCP)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.App.Name != "renamed-service" || cfg.App.Title != "Renamed Service" ||
		cfg.App.Description != "Shared description" || cfg.App.BackgroundInformation != "Shared background" {
		t.Fatalf("App = %+v", cfg.App)
	}
	want := MCP{Name: "renamed-service", Title: "Tools", Description: "Tool description", Version: "2.3.4"}
	if cfg.MCP != want {
		t.Fatalf("MCP = %+v, want %+v", cfg.MCP, want)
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
