package config

import (
	"errors"
	"fmt"

	"github.com/ilyakaznacheev/cleanenv"
)

const (
	DevelopmentEnvironment = "dev"
	ProductionEnvironment  = "prod"
)

// Config holds all application configuration
type Config struct {
	Database Database `toml:"Database"`
	Server   Server   `toml:"Server"`
	App      App      `toml:"App"`
}

// App contains application-wide settings
type App struct {
	Environment string `toml:"Environment" env:"ENVIRONMENT" env-default:"dev"`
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
	ServerDomain               string   `toml:"ServerDomain" env:"SERVER_DOMAIN"`
}

// Database contains database connection settings
type Database struct {
	TursoConnectionString string `toml:"TursoConnectionString" env:"TURSO_CONNECTION_STRING"`
}

// Load reads configuration from the specified file path
// and returns a populated Config struct or an error
func Load(filename string) (*Config, error) {
	var config Config
	err := cleanenv.ReadConfig(filename, &config)
	if err != nil {
		return nil, fmt.Errorf("reading config %q: %w", filename, err)
	}

	if err := config.validate(); err != nil {
		return nil, fmt.Errorf("invalid config %q: %w", filename, err)
	}

	return &config, nil
}

// validate catches misconfigurations that would otherwise surface as
// confusing runtime failures.
func (c *Config) validate() error {
	if c.Database.TursoConnectionString == "" {
		return errors.New("Database.TursoConnectionString is required")
	}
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
