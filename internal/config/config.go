package config

import (
	"errors"
	"fmt"
	"log/slog"
	"os"
	"strings"

	"github.com/ilyakaznacheev/cleanenv"
)

// Mode selects which server configuration is validated.
type Mode string

const (
	ModeWeb Mode = "web"
	ModeMCP Mode = "mcp"
)

const (
	DevelopmentEnvironment = "dev"
	ProductionEnvironment  = "prod"
)

// Config holds all application configuration
type Config struct {
	Database Database `toml:"Database"`
	Server   Server   `toml:"Server"`
	MCP      MCP      `toml:"MCP"`
	App      App      `toml:"App"`
	Log      Log      `toml:"Log"`
}

// App contains application-wide settings
type App struct {
	// Environment defaults to prod so a deployment that forgets to set it
	// never enables development-only behavior such as MCP mock auth.
	Environment           string `toml:"Environment" env:"ENVIRONMENT" env-default:"prod"`
	Name                  string `toml:"Name" env:"APP_NAME" env-default:"starter-b"`
	Title                 string `toml:"Title" env:"APP_TITLE" env-default:"Starter B"`
	Description           string `toml:"Description" env:"APP_DESCRIPTION" env-default:"A production-minded Go starter with HTTP and MCP transports"`
	Version               string `toml:"Version" env:"APP_VERSION" env-default:"0.1.0"`
	WebsiteURL            string `toml:"WebsiteURL" env:"APP_WEBSITE_URL" env-default:"https://github.com/mhpenta/starterB"`
	BackgroundInformation string `toml:"BackgroundInformation" env:"APP_BACKGROUND_INFORMATION" env-default:"Starter B combines the Starter A web stack with Model Context Protocol transports, ready for your application."`
}

// MCP contains optional overrides of the App identity advertised to MCP clients.
type MCP struct {
	Name        string `toml:"Name" env:"MCP_NAME"`
	Title       string `toml:"Title" env:"MCP_TITLE"`
	Description string `toml:"Description" env:"MCP_DESCRIPTION"`
	Version     string `toml:"Version" env:"MCP_VERSION"`
	WebsiteURL  string `toml:"WebsiteURL" env:"MCP_WEBSITE_URL"`
}

// Server contains HTTP/HTTPS server configuration
type Server struct {
	Port                       string   `toml:"Port" env:"SERVER_PORT" env-default:"8080"`
	EnableHTTPS                bool     `toml:"EnableHTTPS" env:"ENABLE_HTTPS" env-default:"false"`
	HTTPSPort                  string   `toml:"HTTPSPort" env:"HTTPS_SERVER_PORT" env-default:"443"`
	AllowedCorsURLs            []string `toml:"AllowedCorsURLs" env:"ALLOWED_CORS_URLS"`
	TaskTimeOutInSeconds       int      `toml:"TaskTimeOutInSeconds" env:"TASK_TIMEOUT_IN_SECONDS" env-default:"30"`
	ReadTimeoutInSeconds       int      `toml:"ReadTimeoutInSeconds" env:"READ_TIMEOUT_IN_SECONDS" env-default:"15"`
	WriteTimeoutInSeconds      int      `toml:"WriteTimeoutInSeconds" env:"WRITE_TIMEOUT_IN_SECONDS" env-default:"35"`
	IdleTimeoutInSeconds       int      `toml:"IdleTimeoutInSeconds" env:"IDLE_TIMEOUT_IN_SECONDS" env-default:"60"`
	RateLimitRequestsPerSecond float64  `toml:"RateLimitRequestsPerSecond" env:"RATE_LIMIT_REQUESTS_PER_SECOND" env-default:"20"`
	RateLimitBurst             int      `toml:"RateLimitBurst" env:"RATE_LIMIT_BURST" env-default:"40"`
	// ShutdownTimeoutInSeconds bounds graceful shutdown of the web and MCP
	// HTTP servers. Keep it below the platform's SIGTERM grace period, which
	// is 10 seconds on Docker and Cloud Run.
	ShutdownTimeoutInSeconds int    `toml:"ShutdownTimeoutInSeconds" env:"SHUTDOWN_TIMEOUT_IN_SECONDS" env-default:"8"`
	ServerDomain             string `toml:"ServerDomain" env:"SERVER_DOMAIN"`
}

// Log controls log output. Format "auto" writes human-readable text when the
// process runs under `go run` or an interactive terminal and Cloud
// Logging-compatible JSON otherwise; "text" and "json" force one encoding.
type Log struct {
	Format string `toml:"Format" env:"LOG_FORMAT" env-default:"auto"`
	Level  string `toml:"Level" env:"LOG_LEVEL" env-default:"info"`
	// GCPProjectID links request logs to Cloud Trace when set. Leave it empty
	// outside Google Cloud.
	GCPProjectID string `toml:"GCPProjectID" env:"GOOGLE_CLOUD_PROJECT"`
}

// Database contains database connection settings
type Database struct {
	TursoConnectionString string `toml:"TursoConnectionString" env:"TURSO_CONNECTION_STRING"`
}

// Load reads configuration, resolves identity defaults, and validates common
// settings plus the selected server's settings.
func Load(filename string, mode Mode) (*Config, error) {
	var config Config
	err := cleanenv.ReadConfig(filename, &config)
	if err != nil {
		return nil, fmt.Errorf("reading config %q: %w", filename, err)
	}

	config.inheritIdentity()
	if err := config.validate(mode); err != nil {
		return nil, fmt.Errorf("invalid config %q: %w", filename, err)
	}

	return &config, nil
}

func (c *Config) inheritIdentity() {
	inherit := func(value *string, fallback, env string) {
		// Explicit environment values, including empty optional metadata, win.
		if _, set := os.LookupEnv(env); !set && *value == "" {
			*value = fallback
		}
	}
	inherit(&c.MCP.Name, c.App.Name, "MCP_NAME")
	inherit(&c.MCP.Title, c.App.Title, "MCP_TITLE")
	inherit(&c.MCP.Description, c.App.Description, "MCP_DESCRIPTION")
	inherit(&c.MCP.Version, c.App.Version, "MCP_VERSION")
	inherit(&c.MCP.WebsiteURL, c.App.WebsiteURL, "MCP_WEBSITE_URL")
}

// validate catches misconfigurations that would otherwise surface as
// confusing runtime failures.
func (c *Config) validate(mode Mode) error {
	if c.Database.TursoConnectionString == "" {
		return errors.New("Database.TursoConnectionString is required")
	}
	if strings.TrimSpace(c.App.Name) == "" {
		return errors.New("App.Name is required")
	}
	switch strings.ToLower(strings.TrimSpace(c.Log.Format)) {
	case "", "auto", "text", "json":
	default:
		return fmt.Errorf("Log.Format %q is not supported (use auto, text, or json)", c.Log.Format)
	}
	if level := strings.TrimSpace(c.Log.Level); level != "" {
		var parsed slog.Level
		if err := parsed.UnmarshalText([]byte(level)); err != nil {
			return fmt.Errorf("Log.Level %q is not supported (use debug, info, warn, or error)", c.Log.Level)
		}
	}
	// Both the web server and MCP HTTP shut down within this bound.
	if c.Server.ShutdownTimeoutInSeconds <= 0 {
		return errors.New("Server.ShutdownTimeoutInSeconds must be positive")
	}
	switch mode {
	case ModeWeb:
		return c.validateWeb()
	case ModeMCP:
		if strings.TrimSpace(c.MCP.Name) == "" {
			return errors.New("MCP.Name is required")
		}
		if strings.TrimSpace(c.MCP.Version) == "" {
			return errors.New("MCP.Version is required")
		}
		return nil
	default:
		return fmt.Errorf("unsupported server mode %q", mode)
	}
}

func (c *Config) validateWeb() error {
	if c.Server.Port == "" {
		return errors.New("Server.Port is required")
	}
	if c.Server.EnableHTTPS && c.Server.ServerDomain == "" {
		return errors.New("Server.ServerDomain is required when EnableHTTPS is true (used for the Let's Encrypt host policy)")
	}
	if c.Server.TaskTimeOutInSeconds <= 0 {
		return errors.New("Server.TaskTimeOutInSeconds must be positive")
	}
	if c.Server.ReadTimeoutInSeconds <= 0 {
		return errors.New("Server.ReadTimeoutInSeconds must be positive")
	}
	if c.Server.WriteTimeoutInSeconds <= c.Server.TaskTimeOutInSeconds {
		return errors.New("Server.WriteTimeoutInSeconds must be greater than Server.TaskTimeOutInSeconds")
	}
	if c.Server.IdleTimeoutInSeconds <= 0 {
		return errors.New("Server.IdleTimeoutInSeconds must be positive")
	}
	if c.Server.RateLimitRequestsPerSecond <= 0 {
		return errors.New("Server.RateLimitRequestsPerSecond must be positive")
	}
	if c.Server.RateLimitBurst <= 0 {
		return errors.New("Server.RateLimitBurst must be positive")
	}
	return nil
}
