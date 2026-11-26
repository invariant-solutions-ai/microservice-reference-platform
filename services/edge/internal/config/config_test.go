// Copyright 2026 Invariant Solutions LLC
// SPDX-License-Identifier: Apache-2.0

package config

import (
	"log/slog"
	"strings"
	"testing"
)

func TestLoad(t *testing.T) {
	t.Setenv("EDGE_TOKEN_MODE", "")
	t.Setenv("EDGE_SERVICE_NAME", "public-edge")
	t.Setenv("EDGE_ADDR", ":9090")
	t.Setenv("ORDERS_URL", "http://localhost:8081")
	t.Setenv("OIDC_ISSUER", "https://issuer.example.com")
	t.Setenv("OIDC_CLIENT_ID", "client-id")
	t.Setenv("OIDC_EXCHANGE_CLIENT_ID", "exchange-id")
	t.Setenv("OIDC_CLIENT_SECRET", "client-secret")
	t.Setenv("OIDC_ACTOR_CLIENT_ID", "actor-id")
	t.Setenv("OIDC_ACTOR_CLIENT_SECRET", "actor-secret")
	t.Setenv("OIDC_SCOPES", "openid profile email")
	t.Setenv("OIDC_AUDIENCE", "microservice-reference-platform")
	t.Setenv("LOG_LEVEL", "debug")
	t.Setenv("AWS_REGION", "us-east-1")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if cfg.ServiceName != "public-edge" {
		t.Errorf("ServiceName = %q, want %q", cfg.ServiceName, "public-edge")
	}
	if cfg.LogLevel != slog.LevelDebug {
		t.Errorf("LogLevel = %v, want debug", cfg.LogLevel)
	}

	if cfg.Addr != ":9090" {
		t.Errorf(
			"Addr = %q, want %q",
			cfg.Addr,
			":9090",
		)
	}

	if got := cfg.OrdersURL.String(); got != "http://localhost:8081" {
		t.Errorf(
			"OrdersURL = %q, want %q",
			got,
			"http://localhost:8081",
		)
	}
	if cfg.OIDCIssuer != "https://issuer.example.com" {
		t.Errorf("OIDCIssuer = %q, want %q", cfg.OIDCIssuer, "https://issuer.example.com")
	}
	if cfg.OIDCClientID != "client-id" {
		t.Errorf("OIDCClientID = %q, want %q", cfg.OIDCClientID, "client-id")
	}
	if cfg.TokenMode != "cognito" {
		t.Errorf("TokenMode = %q, want cognito", cfg.TokenMode)
	}
	if cfg.OIDCAudience != "microservice-reference-platform" {
		t.Errorf("OIDCAudience = %q, want %q", cfg.OIDCAudience, "microservice-reference-platform")
	}
	if cfg.OIDCExchangeClientID != "exchange-id" || cfg.OIDCClientSecret != "client-secret" || cfg.OIDCActorClientID != "actor-id" || cfg.OIDCActorClientSecret != "actor-secret" || len(cfg.OIDCScopes) != 3 {
		t.Fatal("authentication configuration was not populated")
	}
}

func TestLoadFakeTokenMode(t *testing.T) {
	t.Setenv("ORDERS_URL", "http://localhost:8081")
	t.Setenv("OIDC_ISSUER", "https://issuer.example.com")
	t.Setenv("OIDC_CLIENT_ID", "client-id")
	t.Setenv("EDGE_TOKEN_MODE", "fake")
	t.Setenv("DEPLOYMENT_ENVIRONMENT", "local")
	for _, name := range []string{"OIDC_EXCHANGE_CLIENT_ID", "OIDC_CLIENT_SECRET", "OIDC_ACTOR_CLIENT_ID", "OIDC_ACTOR_CLIENT_SECRET", "OIDC_SCOPES", "OIDC_AUDIENCE", "AWS_REGION"} {
		t.Setenv(name, "")
	}

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if cfg.TokenMode != "fake" || cfg.OIDCIssuer == "" || cfg.OIDCClientID == "" {
		t.Fatal("fake mode or incoming authentication configuration was not populated")
	}

	for _, tc := range []struct {
		name  string
		key   string
		value string
		want  string
	}{
		{"nonlocal", "DEPLOYMENT_ENVIRONMENT", "production", "DEPLOYMENT_ENVIRONMENT"},
		{"unset environment", "DEPLOYMENT_ENVIRONMENT", "", "DEPLOYMENT_ENVIRONMENT"},
		{"unknown mode", "EDGE_TOKEN_MODE", "typo", "EDGE_TOKEN_MODE"},
		{"missing issuer", "OIDC_ISSUER", "", "OIDC_ISSUER"},
		{"missing client", "OIDC_CLIENT_ID", "", "OIDC_CLIENT_ID"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv(tc.key, tc.value)
			if _, err := Load(); err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("Load() error = %v, want %s error", err, tc.want)
			}
		})
	}
}

func TestLoadUsesDefaultAddress(t *testing.T) {
	t.Setenv("EDGE_SERVICE_NAME", "")
	t.Setenv("EDGE_ADDR", "")
	t.Setenv("ORDERS_URL", "http://localhost:8081")
	t.Setenv("OIDC_ISSUER", "https://issuer.example.com")
	t.Setenv("OIDC_CLIENT_ID", "client-id")
	t.Setenv("OIDC_EXCHANGE_CLIENT_ID", "exchange-id")
	t.Setenv("OIDC_CLIENT_SECRET", "client-secret")
	t.Setenv("OIDC_ACTOR_CLIENT_ID", "actor-id")
	t.Setenv("OIDC_ACTOR_CLIENT_SECRET", "actor-secret")
	t.Setenv("OIDC_SCOPES", "openid profile email")
	t.Setenv("OIDC_AUDIENCE", "microservice-reference-platform")
	t.Setenv("AWS_REGION", "us-east-1")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if cfg.ServiceName != "edge" {
		t.Errorf("ServiceName = %q, want %q", cfg.ServiceName, "edge")
	}

	if cfg.Addr != ":8080" {
		t.Errorf(
			"Addr = %q, want %q",
			cfg.Addr,
			":8080",
		)
	}
}

func TestLoadRequiresOrdersURL(t *testing.T) {
	t.Setenv("EDGE_SERVICE_NAME", "public-edge")
	t.Setenv("ORDERS_URL", "")
	t.Setenv("OIDC_ISSUER", "https://issuer.example.com")
	t.Setenv("OIDC_CLIENT_ID", "client-id")
	t.Setenv("OIDC_CLIENT_SECRET", "client-secret")
	t.Setenv("OIDC_ACTOR_CLIENT_ID", "actor-id")
	t.Setenv("OIDC_ACTOR_CLIENT_SECRET", "actor-secret")
	t.Setenv("OIDC_SCOPES", "orders/read")
	t.Setenv("OIDC_AUDIENCE", "microservice-reference-platform")
	t.Setenv("AWS_REGION", "us-east-1")

	cfg, err := Load()
	if err == nil {
		t.Fatal("Load() error = nil, want error")
	}
	if cfg.ServiceName != "public-edge" {
		t.Errorf("ServiceName on config error = %q, want %q", cfg.ServiceName, "public-edge")
	}
}

func TestLoadRequiresOIDCIssuer(t *testing.T) {
	t.Setenv("ORDERS_URL", "http://localhost:8081")
	t.Setenv("OIDC_ISSUER", "")
	t.Setenv("OIDC_CLIENT_ID", "client-id")
	t.Setenv("OIDC_AUDIENCE", "microservice-reference-platform")
	t.Setenv("AWS_REGION", "us-east-1")

	if _, err := Load(); err == nil {
		t.Fatal("Load() error = nil, want OIDC_ISSUER error")
	}
}

func TestLoadRequiresOIDCAudience(t *testing.T) {
	t.Setenv("ORDERS_URL", "http://localhost:8081")
	t.Setenv("OIDC_ISSUER", "https://issuer.example.com")
	t.Setenv("OIDC_AUDIENCE", "")
	t.Setenv("OIDC_CLIENT_ID", "client-id")
	t.Setenv("OIDC_EXCHANGE_CLIENT_ID", "exchange-id")
	t.Setenv("OIDC_CLIENT_SECRET", "client-secret")
	t.Setenv("OIDC_ACTOR_CLIENT_ID", "actor-id")
	t.Setenv("OIDC_ACTOR_CLIENT_SECRET", "actor-secret")
	t.Setenv("OIDC_SCOPES", "orders/read")
	t.Setenv("AWS_REGION", "us-east-1")

	if _, err := Load(); err == nil || !strings.Contains(err.Error(), "OIDC_AUDIENCE") {
		t.Fatal("Load() error = nil, want OIDC_AUDIENCE error")
	}
}

func TestLoadRequiresOIDCClientID(t *testing.T) {
	t.Setenv("ORDERS_URL", "http://localhost:8081")
	t.Setenv("OIDC_ISSUER", "https://issuer.example.com")
	t.Setenv("OIDC_AUDIENCE", "microservice-reference-platform")
	t.Setenv("OIDC_CLIENT_ID", "")
	t.Setenv("OIDC_CLIENT_SECRET", "client-secret")
	t.Setenv("OIDC_SCOPES", "openid profile email")
	t.Setenv("AWS_REGION", "us-east-1")

	if _, err := Load(); err == nil {
		t.Fatal("Load() error = nil, want OIDC_CLIENT_ID error")
	}
}

func TestLoadRequiresOIDCClientSecret(t *testing.T) {
	t.Setenv("ORDERS_URL", "http://localhost:8081")
	t.Setenv("OIDC_ISSUER", "https://issuer.example.com")
	t.Setenv("OIDC_AUDIENCE", "microservice-reference-platform")
	t.Setenv("OIDC_CLIENT_ID", "client-id")
	t.Setenv("OIDC_EXCHANGE_CLIENT_ID", "exchange-id")
	t.Setenv("OIDC_CLIENT_SECRET", "")
	t.Setenv("OIDC_SCOPES", "openid profile email")
	t.Setenv("AWS_REGION", "us-east-1")

	if _, err := Load(); err == nil || !strings.Contains(err.Error(), "OIDC_CLIENT_SECRET") {
		t.Fatal("Load() should report missing OIDC_CLIENT_SECRET")
	}
}

func TestLoadRequiresAWSRegion(t *testing.T) {
	t.Setenv("ORDERS_URL", "http://localhost:8081")
	t.Setenv("OIDC_ISSUER", "https://issuer.example.com")
	t.Setenv("OIDC_AUDIENCE", "microservice-reference-platform")
	t.Setenv("OIDC_CLIENT_ID", "client-id")
	t.Setenv("OIDC_EXCHANGE_CLIENT_ID", "exchange-id")
	t.Setenv("OIDC_CLIENT_SECRET", "client-secret")
	t.Setenv("OIDC_ACTOR_CLIENT_ID", "actor-id")
	t.Setenv("OIDC_ACTOR_CLIENT_SECRET", "actor-secret")
	t.Setenv("OIDC_SCOPES", "orders/read")
	t.Setenv("AWS_REGION", "")

	if _, err := Load(); err == nil || !strings.Contains(err.Error(), "AWS_REGION") {
		t.Fatal("Load() error = nil, want AWS_REGION error")
	}
}

func TestLoadRequiresDelegationConfiguration(t *testing.T) {
	for _, missing := range []string{"OIDC_EXCHANGE_CLIENT_ID", "OIDC_ACTOR_CLIENT_ID", "OIDC_ACTOR_CLIENT_SECRET", "OIDC_SCOPES"} {
		t.Run(missing, func(t *testing.T) {
			t.Setenv("ORDERS_URL", "http://localhost:8081")
			t.Setenv("OIDC_ISSUER", "https://issuer.example.com")
			t.Setenv("OIDC_CLIENT_ID", "client-id")
			t.Setenv("OIDC_EXCHANGE_CLIENT_ID", "exchange-id")
			t.Setenv("OIDC_CLIENT_SECRET", "client-secret")
			t.Setenv("OIDC_ACTOR_CLIENT_ID", "actor-id")
			t.Setenv("OIDC_ACTOR_CLIENT_SECRET", "actor-secret")
			t.Setenv("OIDC_AUDIENCE", "orders")
			t.Setenv("OIDC_SCOPES", "orders/read")
			t.Setenv(missing, "")
			if _, err := Load(); err == nil || !strings.Contains(err.Error(), missing) {
				t.Fatalf("Load() error = %v, want missing %s", err, missing)
			}
		})
	}
}

func TestLoadRejectsInvalidOrdersURL(t *testing.T) {
	tests := []struct {
		name  string
		value string
	}{
		{
			name:  "missing scheme",
			value: "localhost:8081",
		},
		{
			name:  "missing host",
			value: "http://",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("OIDC_ISSUER", "https://issuer.example.com")
			t.Setenv("OIDC_AUDIENCE", "microservice-reference-platform")
			t.Setenv(
				"ORDERS_URL",
				tt.value,
			)

			_, err := Load()
			if err == nil {
				t.Fatal("Load() error = nil, want error")
			}
		})
	}
}
