package config

import (
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/url"
	"strconv"
	"time"

	"github.com/caarlos0/env/v11"
)

var (
	ErrInvalidDBPort         = errors.New("DB_PORT must be between 1 and 65535")
	ErrInvalidDBSSLMode      = errors.New("DB_SSLMODE must be disable, allow, prefer, require, verify-ca or verify-full")
	ErrInvalidShutdownPeriod = errors.New("SHUTDOWN_TIMEOUT must be positive")
	ErrInvalidSessionTTL     = errors.New("SESSION_TTL must be positive")
	ErrInvalidStorageURL     = errors.New("STORAGE_ENDPOINT must be an HTTP(S) origin")
	ErrInvalidConcurrency    = errors.New("PHOTO_CONCURRENCY must be positive")
)

type Config struct {
	ServerHost      string        `env:"SERVER_HOST,required,notEmpty"`
	LogLevel        slog.Level    `env:"LOG_LEVEL,required,notEmpty"`
	DefaultLocale   string        `env:"DEFAULT_LOCALE" envDefault:"ca"`
	CookieSecure    bool          `env:"COOKIE_SECURE" envDefault:"true"`
	ShutdownTimeout time.Duration `env:"SHUTDOWN_TIMEOUT" envDefault:"10s"`
	SessionTTL      time.Duration `env:"SESSION_TTL" envDefault:"720h"`
	DefaultTimezone string        `env:"DEFAULT_TIMEZONE" envDefault:"Europe/Madrid"`
	Registration    bool          `env:"REGISTRATION_ENABLED" envDefault:"false"`
	Database        Database      `envPrefix:"DB_"`
	Storage         Storage       `envPrefix:"STORAGE_"`
	PhotoWorkers    int           `env:"PHOTO_CONCURRENCY" envDefault:"1"`
}

type Storage struct {
	Endpoint  string `env:"ENDPOINT,required,notEmpty"`
	Region    string `env:"REGION" envDefault:"us-east-1"`
	Bucket    string `env:"BUCKET,required,notEmpty"`
	AccessKey string `env:"ACCESS_KEY,required,notEmpty"`
	SecretKey string `env:"SECRET_KEY,required,notEmpty"`
}

func (s *Storage) validate() error {
	u, err := url.Parse(s.Endpoint)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" ||
		(u.Path != "" && u.Path != "/") {
		return ErrInvalidStorageURL
	}
	return nil
}

type Database struct {
	Host     string `env:"HOST,required,notEmpty"`
	Port     int    `env:"PORT" envDefault:"5432"`
	Name     string `env:"NAME,required,notEmpty"`
	User     string `env:"USER,required,notEmpty"`
	Password string `env:"PASSWORD,required,notEmpty"`
	SSLMode  string `env:"SSLMODE" envDefault:"disable"`
}

func (d *Database) URL() string {
	u := url.URL{
		Scheme:   "postgres",
		User:     url.UserPassword(d.User, d.Password),
		Host:     net.JoinHostPort(d.Host, strconv.Itoa(d.Port)),
		Path:     "/" + d.Name,
		RawQuery: url.Values{"sslmode": {d.SSLMode}}.Encode(),
	}
	return u.String()
}

func (d *Database) validate() error {
	if d.Port < 1 || d.Port > 65535 {
		return ErrInvalidDBPort
	}
	switch d.SSLMode {
	case "disable", "allow", "prefer", "require", "verify-ca", "verify-full":
		return nil
	default:
		return ErrInvalidDBSSLMode
	}
}

func New() (*Config, error) {
	var cfg Config
	if err := env.Parse(&cfg); err != nil {
		return nil, fmt.Errorf("failed to parse config: %w", err)
	}
	if err := cfg.Database.validate(); err != nil {
		return nil, err
	}
	if err := cfg.Storage.validate(); err != nil {
		return nil, err
	}
	switch {
	case cfg.ShutdownTimeout <= 0:
		return nil, ErrInvalidShutdownPeriod
	case cfg.SessionTTL <= 0:
		return nil, ErrInvalidSessionTTL
	case cfg.PhotoWorkers <= 0:
		return nil, ErrInvalidConcurrency
	}
	if _, err := time.LoadLocation(cfg.DefaultTimezone); err != nil || cfg.DefaultTimezone == "Local" {
		return nil, fmt.Errorf("invalid DEFAULT_TIMEZONE %q", cfg.DefaultTimezone)
	}
	return &cfg, nil
}
