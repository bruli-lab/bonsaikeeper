package config

import (
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/url"
	"regexp"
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
	ErrInvalidNtfyURL        = errors.New("NTFY_URL and NTFY_PUBLIC_URL must be HTTP(S) URLs")
	ErrMissingNtfySettings   = errors.New("NTFY_USER, NTFY_PASSWORD and NTFY_ACTIONS_TOPIC are required with NTFY_URL")
	ErrInvalidActionsTopic   = errors.New("NTFY_ACTIONS_TOPIC must have 1 to 64 letters, digits, dashes or underscores")
	ErrInvalidReminderTimers = errors.New("REMINDER_TICK and REMINDER_TIMEOUT must be positive")
	ErrInvalidPublicURL      = errors.New("PUBLIC_URL must be an HTTP(S) URL")
)

var topicPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)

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
	PublicURL       string        `env:"PUBLIC_URL"`
	Ntfy            Ntfy          `envPrefix:"NTFY_"`
	ReminderTick    time.Duration `env:"REMINDER_TICK" envDefault:"1m"`
	ReminderTimeout time.Duration `env:"REMINDER_TIMEOUT" envDefault:"30s"`
}

type Ntfy struct {
	URL          string `env:"URL"`
	PublicURL    string `env:"PUBLIC_URL"`
	User         string `env:"USER"`
	Password     string `env:"PASSWORD"`
	ActionToken  string `env:"ACTION_TOKEN"`
	ActionsTopic string `env:"ACTIONS_TOPIC"`
}

func (n *Ntfy) Enabled() bool { return n.URL != "" }

func (n *Ntfy) validate() error {
	if !n.Enabled() {
		return nil
	}
	if !httpURL(n.URL) || (n.PublicURL != "" && !httpURL(n.PublicURL)) {
		return ErrInvalidNtfyURL
	}
	if n.User == "" || n.Password == "" || n.ActionsTopic == "" {
		return ErrMissingNtfySettings
	}
	if !topicPattern.MatchString(n.ActionsTopic) {
		return ErrInvalidActionsTopic
	}
	return nil
}

func httpURL(value string) bool {
	u, err := url.Parse(value)
	return err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Host != "" && u.User == nil && u.RawQuery == "" && u.Fragment == ""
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
	if err := cfg.Ntfy.validate(); err != nil {
		return nil, err
	}
	if cfg.PublicURL != "" && !httpURL(cfg.PublicURL) {
		return nil, ErrInvalidPublicURL
	}
	switch {
	case cfg.ShutdownTimeout <= 0:
		return nil, ErrInvalidShutdownPeriod
	case cfg.SessionTTL <= 0:
		return nil, ErrInvalidSessionTTL
	case cfg.PhotoWorkers <= 0:
		return nil, ErrInvalidConcurrency
	case cfg.ReminderTick <= 0 || cfg.ReminderTimeout <= 0:
		return nil, ErrInvalidReminderTimers
	}
	if _, err := time.LoadLocation(cfg.DefaultTimezone); err != nil || cfg.DefaultTimezone == "Local" {
		return nil, fmt.Errorf("invalid DEFAULT_TIMEZONE %q", cfg.DefaultTimezone)
	}
	return &cfg, nil
}
