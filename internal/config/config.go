// Package config reads runtime settings from the environment.
package config

import (
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

// Database drivers supported by internal/database.
const (
	DriverPostgres = "postgres"
	DriverSQLite   = "sqlite"
)

type Config struct {
	App  App
	DB   DB
	Auth Auth
	// Payment gateway name → webhook signing secret. Gateways not listed are refused.
	PaymentWebhookSecrets map[string]string
}

type App struct {
	Name string
	Env  string // local | test | staging | production
	Port string
	// Frontend base URL, used in links sent by email (password reset).
	FrontendURL string
	// Browser origins allowed to call the API (comma-separated). In local env any
	// http://localhost:<port> origin is allowed as well.
	CORSAllowedOrigins []string
}

type DB struct {
	Driver       string // postgres | sqlite
	URL          string // postgres URL, or sqlite file path / "file:..." DSN
	MaxOpenConns int
	MaxIdleConns int
}

type Auth struct {
	JWTSecret        string
	AccessTokenTTL   time.Duration
	RefreshTokenTTL  time.Duration
	PasswordResetTTL time.Duration
}

func (a App) IsLocal() bool { return a.Env == "local" }

// Load reads the environment. It returns every problem at once instead of
// stopping at the first one.
func Load() (Config, error) {
	var errs []error
	cfg := Config{
		App: App{
			Name:               env("APP_NAME", "HMS"),
			Env:                env("APP_ENV", "local"),
			Port:               env("APP_PORT", "8080"),
			FrontendURL:        strings.TrimRight(env("APP_FRONTEND_URL", "http://localhost:4200"), "/"),
			CORSAllowedOrigins: splitList(env("CORS_ALLOWED_ORIGINS", "http://localhost:4200")),
		},
		DB: DB{
			Driver:       env("DB_DRIVER", DriverPostgres),
			URL:          os.Getenv("DB_URL"),
			MaxOpenConns: envInt("DB_MAX_OPEN_CONNS", 25, &errs),
			MaxIdleConns: envInt("DB_MAX_IDLE_CONNS", 5, &errs),
		},
		Auth: Auth{
			JWTSecret:        os.Getenv("JWT_SECRET"),
			AccessTokenTTL:   time.Duration(envInt("JWT_ACCESS_TTL_MINUTES", 15, &errs)) * time.Minute,
			RefreshTokenTTL:  time.Duration(envInt("JWT_REFRESH_TTL_DAYS", 30, &errs)) * 24 * time.Hour,
			PasswordResetTTL: time.Duration(envInt("PASSWORD_RESET_TTL_MINUTES", 30, &errs)) * time.Minute,
		},
	}
	cfg.PaymentWebhookSecrets = envSecrets("PAYMENT_WEBHOOK_SECRETS", &errs)
	if err := cfg.DB.Validate(); err != nil {
		errs = append(errs, err)
	}
	if len(cfg.Auth.JWTSecret) < 32 {
		errs = append(errs, errors.New("JWT_SECRET is required and must be at least 32 characters"))
	}
	return cfg, errors.Join(errs...)
}

// Validate checks the driver/URL pair. Also used by the test database helper.
func (d DB) Validate() error {
	switch d.Driver {
	case DriverPostgres, DriverSQLite:
	default:
		return fmt.Errorf("DB_DRIVER must be %q or %q, got %q", DriverPostgres, DriverSQLite, d.Driver)
	}
	if d.URL == "" {
		return errors.New("DB_URL is required")
	}
	return nil
}

func env(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}

func envInt(key string, fallback int, errs *[]error) int {
	v := strings.TrimSpace(os.Getenv(key))
	if v == "" {
		return fallback
	}
	n, err := strconv.Atoi(v)
	if err != nil || n <= 0 {
		*errs = append(*errs, fmt.Errorf("%s must be a positive integer", key))
		return fallback
	}
	return n
}

// envSecrets reads "name=secret,name=secret".
func envSecrets(key string, errs *[]error) map[string]string {
	out := map[string]string{}
	for _, item := range splitList(os.Getenv(key)) {
		name, secret, ok := strings.Cut(item, "=")
		if !ok || name == "" || name == "manual" || len(secret) < 16 {
			*errs = append(*errs, fmt.Errorf("%s must be gateway=secret pairs (secret of 16+ characters; the name \"manual\" is reserved)", key))
			continue
		}
		out[name] = secret
	}
	return out
}

func splitList(s string) []string {
	var out []string
	for _, p := range strings.Split(s, ",") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}
