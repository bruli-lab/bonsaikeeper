package config

import (
	"encoding/base64"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/url"
	"strconv"
	"time"

	"github.com/caarlos0/env/v11"
)

const backupKeyBytes = 32

var (
	ErrInvalidDBPort         = errors.New("DB_PORT must be between 1 and 65535")
	ErrInvalidDBSSLMode      = errors.New("DB_SSLMODE must be disable, allow, prefer, require, verify-ca or verify-full")
	ErrInvalidShutdownPeriod = errors.New("SHUTDOWN_TIMEOUT must be positive")
	ErrInvalidSessionTTL     = errors.New("SESSION_TTL must be positive")
	ErrInvalidStorageURL     = errors.New("STORAGE_ENDPOINT must be an HTTP(S) origin")
	ErrInvalidConcurrency    = errors.New("PHOTO_CONCURRENCY must be positive")
	ErrInvalidNtfyURL        = errors.New("NTFY_URL must be an HTTP(S) URL")
	ErrMissingNtfySettings   = errors.New("NTFY_USER and NTFY_PASSWORD are required with NTFY_URL")
	ErrInvalidReminderTimers = errors.New("REMINDER_TICK and REMINDER_TIMEOUT must be positive")
	ErrInvalidPublicURL      = errors.New("PUBLIC_URL must be an HTTP(S) URL")
	ErrInvalidClaudeURL      = errors.New("DIAGNOSIS_API_URL must be an HTTP(S) URL")
	ErrInvalidClaudeEffort   = errors.New("DIAGNOSIS_EFFORT must be low, medium, high, xhigh or max")
	ErrInvalidClaudeTimeout  = errors.New("DIAGNOSIS_TIMEOUT must be positive")
	ErrInvalidBackupKey      = errors.New("BACKUP_SECRET_KEY must be 32 bytes in base64")
	ErrInvalidBackupTick     = errors.New("BACKUP_TICK must be positive")
	ErrInvalidDiagnosisLimit = errors.New("DIAGNOSIS_DAILY_LIMIT must not be negative")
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
	PublicURL       string        `env:"PUBLIC_URL"`
	ClientIPHeader  string        `env:"CLIENT_IP_HEADER"`
	Ntfy            Ntfy          `envPrefix:"NTFY_"`
	ReminderTick    time.Duration `env:"REMINDER_TICK" envDefault:"1m"`
	ReminderTimeout time.Duration `env:"REMINDER_TIMEOUT" envDefault:"30s"`
	Claude          Claude
	Backup          Backup `envPrefix:"BACKUP_"`
}

type Backup struct {
	SecretKey string        `env:"SECRET_KEY"`
	Tick      time.Duration `env:"TICK" envDefault:"30s"`
}

func (b *Backup) Enabled() bool { return b.SecretKey != "" }

func (b *Backup) Key() ([]byte, error) {
	key, err := base64.StdEncoding.DecodeString(b.SecretKey)
	if err != nil || len(key) != backupKeyBytes {
		return nil, ErrInvalidBackupKey
	}
	return key, nil
}

func (b *Backup) validate() error {
	if b.Tick <= 0 {
		return ErrInvalidBackupTick
	}
	if !b.Enabled() {
		return nil
	}
	_, err := b.Key()
	return err
}

type Claude struct {
	APIKey     string        `env:"ANTHROPIC_API_KEY"`
	BaseURL    string        `env:"DIAGNOSIS_API_URL"`
	Model      string        `env:"DIAGNOSIS_MODEL" envDefault:"claude-opus-5-5"`
	Effort     string        `env:"DIAGNOSIS_EFFORT" envDefault:"high"`
	Timeout    time.Duration `env:"DIAGNOSIS_TIMEOUT" envDefault:"90s"`
	DailyLimit int           `env:"DIAGNOSIS_DAILY_LIMIT" envDefault:"10"`
}

func (c *Claude) Enabled() bool { return c.APIKey != "" }

func (c *Claude) validate() error {
	switch {
	case c.BaseURL != "" && !httpURL(c.BaseURL):
		return ErrInvalidClaudeURL
	case c.Timeout <= 0:
		return ErrInvalidClaudeTimeout
	case c.DailyLimit < 0:
		return ErrInvalidDiagnosisLimit
	}
	switch c.Effort {
	case "low", "medium", "high", "xhigh", "max":
		return nil
	default:
		return ErrInvalidClaudeEffort
	}
}

type Ntfy struct {
	URL      string `env:"URL"`
	User     string `env:"USER"`
	Password string `env:"PASSWORD"`
}

func (n *Ntfy) Enabled() bool { return n.URL != "" }

func (n *Ntfy) validate() error {
	if !n.Enabled() {
		return nil
	}
	if !httpURL(n.URL) {
		return ErrInvalidNtfyURL
	}
	if n.User == "" || n.Password == "" {
		return ErrMissingNtfySettings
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
	for _, validate := range []func() error{
		cfg.Database.validate, cfg.Storage.validate, cfg.Ntfy.validate, cfg.Claude.validate, cfg.Backup.validate,
	} {
		if err := validate(); err != nil {
			return nil, err
		}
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
