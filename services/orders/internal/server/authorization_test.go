// Copyright 2026 Invariant Solutions LLC
// SPDX-License-Identifier: Apache-2.0

package server

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/invariant-solutions-ai/microservice-reference-platform/shared/auth"
)

type scopeAuthenticator struct{}

func (scopeAuthenticator) Authenticate(_ context.Context, token string) (*auth.Identity, error) {
	switch token {
	case "read":
		return &auth.Identity{Subject: "user", Scopes: []string{"orders/read"}}, nil
	case "write":
		return &auth.Identity{Subject: "user", Scopes: []string{"orders/write"}}, nil
	case "similar":
		return &auth.Identity{Subject: "user", Scopes: []string{"orders/read-extra"}}, nil
	default:
		return nil, errors.New("invalid token")
	}
}

func TestOrderRoutesRequireScopes(t *testing.T) {
	handler := NewHandler(nil, nil, nil, scopeAuthenticator{})
	for _, tt := range []struct {
		name, method, path, authorization string
		status                            int
	}{
		{"missing token", "GET", "/orders/invalid", "", http.StatusUnauthorized},
		{"invalid token", "GET", "/orders/invalid", "Bearer invalid", http.StatusUnauthorized},
		{"wrong scheme", "POST", "/orders", "Basic write", http.StatusUnauthorized},
		{"read scope cannot write", "POST", "/orders", "Bearer read", http.StatusForbidden},
		{"write scope cannot read", "GET", "/orders/invalid", "Bearer write", http.StatusForbidden},
		{"scope must match exactly", "GET", "/orders/invalid", "Bearer similar", http.StatusForbidden},
		{"read scope reaches handler", "GET", "/orders/invalid", "Bearer read", http.StatusBadRequest},
		{"write scope reaches handler", "POST", "/orders", "Bearer write", http.StatusBadRequest},
	} {
		t.Run(tt.name, func(t *testing.T) {
			request := httptest.NewRequest(tt.method, tt.path, strings.NewReader("invalid"))
			request.Header.Set("Authorization", tt.authorization)
			response := httptest.NewRecorder()
			handler.ServeHTTP(response, request)
			if response.Code != tt.status {
				t.Fatalf("status = %d, want %d", response.Code, tt.status)
			}
			if tt.status == http.StatusForbidden && !strings.Contains(response.Header().Get("WWW-Authenticate"), "insufficient_scope") {
				t.Fatal("missing insufficient_scope challenge")
			}
		})
	}
}

func TestMissingAuthenticatorFailsClosed(t *testing.T) {
	handler := NewHandler(nil, nil, nil, nil)
	request := httptest.NewRequest(http.MethodGet, "/orders/invalid", nil)
	request.Header.Set("Authorization", "Bearer token")
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401", response.Code)
	}
}
