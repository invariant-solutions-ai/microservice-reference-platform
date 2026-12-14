// Copyright 2026 Invariant Solutions LLC
// SPDX-License-Identifier: Apache-2.0

package config

import (
	"strings"
	"testing"
)

func TestLocalClientAuthenticationConfiguration(t *testing.T) {
	t.Setenv("ORDERS_URL", "http://localhost:8081")
	t.Setenv("DEPLOYMENT_ENVIRONMENT", "local")
	t.Setenv("EDGE_TOKEN_MODE", "fake")
	t.Setenv("EDGE_LOCAL_CLIENT_AUTH", "fake")
	t.Setenv("EDGE_ADDR", "127.0.0.1:8080")
	t.Setenv("OIDC_ISSUER", "")
	t.Setenv("OIDC_CLIENT_ID", "")
	t.Setenv("EDGE_LOCAL_ALLOW_NON_LOOPBACK", "")

	cfg, err := Load()
	if err != nil || !cfg.LocalClientAuth || cfg.TokenMode != "fake" {
		t.Fatalf("Load() = %#v, %v", cfg, err)
	}
	for _, tt := range []struct {
		name, key, value, want string
	}{
		{"nonlocal environment", "DEPLOYMENT_ENVIRONMENT", "production", "EDGE_LOCAL_CLIENT_AUTH"},
		{"real exchanger", "EDGE_TOKEN_MODE", "cognito", "EDGE_LOCAL_CLIENT_AUTH"},
		{"all interfaces", "EDGE_ADDR", ":8080", "EDGE_LOCAL_CLIENT_AUTH"},
		{"nonloopback address", "EDGE_ADDR", "0.0.0.0:8080", "EDGE_LOCAL_CLIENT_AUTH"},
		{"invalid mode", "EDGE_LOCAL_CLIENT_AUTH", "typo", "EDGE_LOCAL_CLIENT_AUTH"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv(tt.key, tt.value)
			if _, err := Load(); err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("Load() error = %v, want %s error", err, tt.want)
			}
		})
	}
}

func TestLocalClientAuthenticationNonLoopbackOptIn(t *testing.T) {
	t.Setenv("ORDERS_URL", "http://orders:8081")
	t.Setenv("DEPLOYMENT_ENVIRONMENT", "local")
	t.Setenv("EDGE_TOKEN_MODE", "fake")
	t.Setenv("EDGE_LOCAL_CLIENT_AUTH", "fake")
	t.Setenv("EDGE_ADDR", ":8080")
	t.Setenv("EDGE_LOCAL_ALLOW_NON_LOOPBACK", "true")
	if cfg, err := Load(); err != nil || !cfg.LocalClientAuth {
		t.Fatalf("Load() = %#v, %v", cfg, err)
	}
	t.Setenv("DEPLOYMENT_ENVIRONMENT", "production")
	if _, err := Load(); err == nil {
		t.Fatal("non-loopback opt-in bypassed the local environment requirement")
	}
}
