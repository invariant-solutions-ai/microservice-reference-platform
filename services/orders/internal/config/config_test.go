// Copyright 2026 Invariant Solutions LLC
// SPDX-License-Identifier: Apache-2.0

package config

import (
	"log/slog"
	"slices"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
)

func TestLoadServiceName(t *testing.T) {
	for _, tt := range []struct {
		name  string
		value string
		want  string
	}{
		{name: "configured", value: "order-service", want: "order-service"},
		{name: "default", value: "", want: "orders"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			setOIDCEnvironment(t)
			t.Setenv("ORDERS_SERVICE_NAME", tt.value)
			cfg, err := Load()
			if err != nil {
				t.Fatalf("Load() error = %v", err)
			}

			if cfg.ServiceName != tt.want {
				t.Errorf("ServiceName = %q, want %q", cfg.ServiceName, tt.want)
			}
		})
	}
}

func TestLoadDebugLogLevel(t *testing.T) {
	setOIDCEnvironment(t)
	t.Setenv("LOG_LEVEL", "debug")
	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if cfg.LogLevel != slog.LevelDebug {
		t.Errorf("LogLevel = %v, want debug", cfg.LogLevel)
	}
}

func TestLoadPostgresSettings(t *testing.T) {
	for _, tt := range []struct {
		name     string
		host     string
		port     string
		database string
		user     string
		password string
		wantHost string
		wantPort uint16
		wantDB   string
		wantUser string
	}{
		{name: "defaults", wantHost: "localhost", wantPort: 5432, wantDB: "orders", wantUser: "orders"},
		{name: "configured", host: "::1", port: "5433", database: "orders/test", user: "orders@user", password: "p@ss:/word", wantHost: "::1", wantPort: 5433, wantDB: "orders/test", wantUser: "orders@user"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			setOIDCEnvironment(t)
			t.Setenv("POSTGRES_HOST", tt.host)
			t.Setenv("POSTGRES_PORT", tt.port)
			t.Setenv("POSTGRES_DATABASE", tt.database)
			t.Setenv("POSTGRES_USER", tt.user)
			t.Setenv("POSTGRES_PASSWORD", tt.password)
			t.Setenv("PGSSLMODE", "")
			cfg, err := Load()
			if err != nil {
				t.Fatalf("Load() error = %v", err)
			}
			poolConfig, err := pgxpool.ParseConfig(cfg.DatabaseURL)
			if err != nil {
				t.Fatal("invalid database configuration")
			}
			conn := poolConfig.ConnConfig
			if conn.Host != tt.wantHost || conn.Port != tt.wantPort || conn.Database != tt.wantDB || conn.User != tt.wantUser || conn.Password != tt.password {
				t.Error("PostgreSQL connection settings do not match environment")
			}
			if conn.TLSConfig == nil || conn.TLSConfig.InsecureSkipVerify || conn.TLSConfig.ServerName != tt.wantHost || len(conn.Fallbacks) != 0 {
				t.Error("default PostgreSQL connection must verify the server without a plaintext fallback")
			}
		})
	}
}

func TestLoadPostgresTLSDisabledForLocalDevelopment(t *testing.T) {
	setOIDCEnvironment(t)
	t.Setenv("PGSSLMODE", "disable")
	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}

	poolConfig, err := pgxpool.ParseConfig(cfg.DatabaseURL)
	if err != nil {
		t.Fatal(err)
	}
	if poolConfig.ConnConfig.TLSConfig != nil || len(poolConfig.ConnConfig.Fallbacks) != 0 {
		t.Fatal("expected PostgreSQL TLS to be disabled")
	}
}

func TestLoadRequiresOIDCSettings(t *testing.T) {
	for _, name := range []string{"OIDC_ISSUER", "OIDC_EXCHANGE_CLIENT_ID", "OIDC_AUDIENCE"} {
		t.Run(name, func(t *testing.T) {
			setOIDCEnvironment(t)
			t.Setenv(name, "")
			if _, err := Load(); err == nil {
				t.Fatalf("Load() error = nil, want %s error", name)
			}
		})
	}
}

func setOIDCEnvironment(t *testing.T) {
	t.Helper()
	t.Setenv("ORDERS_TOKEN_MODE", "")
	t.Setenv("OIDC_ISSUER", "https://issuer.example.com")
	t.Setenv("OIDC_EXCHANGE_CLIENT_ID", "edge-delegation")
	t.Setenv("OIDC_AUDIENCE", "orders")
}

func TestLoadLocalFakeVerification(t *testing.T) {
	t.Setenv("ORDERS_TOKEN_MODE", "fake")
	t.Setenv("DEPLOYMENT_ENVIRONMENT", "local")
	t.Setenv("ORDERS_FAKE_JWKS_URL", "http://localhost:8080/.well-known/jwks.json")
	t.Setenv("OIDC_ISSUER", "")
	t.Setenv("OIDC_EXCHANGE_CLIENT_ID", "")
	t.Setenv("OIDC_AUDIENCE", "")
	cfg, err := Load()
	if err != nil || cfg.TokenMode != "fake" || cfg.FakeJWKSURL == "" {
		t.Fatalf("Load() = %#v, %v", cfg, err)
	}
	for _, tc := range []struct{ name, key, value, want string }{
		{"nonlocal", "DEPLOYMENT_ENVIRONMENT", "production", "DEPLOYMENT_ENVIRONMENT"},
		{"invalid mode", "ORDERS_TOKEN_MODE", "typo", "ORDERS_TOKEN_MODE"},
		{"invalid URL", "ORDERS_FAKE_JWKS_URL", "file:///tmp/keys", "ORDERS_FAKE_JWKS_URL"},
		{"credentials in URL", "ORDERS_FAKE_JWKS_URL", "http://user:pass@localhost/keys", "ORDERS_FAKE_JWKS_URL"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv(tc.key, tc.value)
			if _, err := Load(); err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("Load() error = %v, want %s error", err, tc.want)
			}
		})
	}
}

func TestLoadPublisher(t *testing.T) {
	t.Setenv("POSTGRES_HOST", "database")
	t.Setenv("KAFKA_BROKERS", "")
	if _, err := LoadPublisher(); err == nil {
		t.Fatal("LoadPublisher() accepted missing brokers")
	}
	t.Setenv("KAFKA_BROKERS", "one:9092, two:9092")
	cfg, err := LoadPublisher()
	if err != nil || !slices.Equal(cfg.KafkaBrokers, []string{"one:9092", "two:9092"}) || !strings.Contains(cfg.DatabaseURL, "@database:") {
		t.Fatalf("LoadPublisher() = %+v, %v", cfg, err)
	}
}
