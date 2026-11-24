// Copyright 2026 Invariant Solutions LLC
// SPDX-License-Identifier: Apache-2.0

package config

import (
	"log/slog"
	"testing"
)

func TestLoad(t *testing.T) {
	t.Setenv("EDGE_SERVICE_NAME", "public-edge")
	t.Setenv("EDGE_ADDR", ":9090")
	t.Setenv("ORDERS_URL", "http://localhost:8081")
	t.Setenv("OIDC_ISSUER", "https://issuer.example.com")
	t.Setenv("OIDC_CLIENT_ID", "client-id")
	t.Setenv("OIDC_AUDIENCE", "microservice-reference-platform")
	t.Setenv("LOG_LEVEL", "debug")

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
	if cfg.OIDCAudience != "microservice-reference-platform" {
		t.Errorf("OIDCAudience = %q, want %q", cfg.OIDCAudience, "microservice-reference-platform")
	}
}

func TestLoadUsesDefaultAddress(t *testing.T) {
	t.Setenv("EDGE_SERVICE_NAME", "")
	t.Setenv("EDGE_ADDR", "")
	t.Setenv("ORDERS_URL", "http://localhost:8081")
	t.Setenv("OIDC_ISSUER", "https://issuer.example.com")
	t.Setenv("OIDC_CLIENT_ID", "client-id")
	t.Setenv("OIDC_AUDIENCE", "microservice-reference-platform")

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
	t.Setenv("OIDC_AUDIENCE", "microservice-reference-platform")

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

	if _, err := Load(); err == nil {
		t.Fatal("Load() error = nil, want OIDC_ISSUER error")
	}
}

func TestLoadRequiresOIDCAudience(t *testing.T) {
	t.Setenv("ORDERS_URL", "http://localhost:8081")
	t.Setenv("OIDC_ISSUER", "https://issuer.example.com")
	t.Setenv("OIDC_AUDIENCE", "")
	t.Setenv("OIDC_CLIENT_ID", "client-id")

	if _, err := Load(); err == nil {
		t.Fatal("Load() error = nil, want OIDC_AUDIENCE error")
	}
}

func TestLoadRequiresOIDCClientID(t *testing.T) {
	t.Setenv("ORDERS_URL", "http://localhost:8081")
	t.Setenv("OIDC_ISSUER", "https://issuer.example.com")
	t.Setenv("OIDC_AUDIENCE", "microservice-reference-platform")
	t.Setenv("OIDC_CLIENT_ID", "")

	if _, err := Load(); err == nil {
		t.Fatal("Load() error = nil, want OIDC_CLIENT_ID error")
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
