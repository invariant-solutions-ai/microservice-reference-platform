// Copyright 2026 Invariant Solutions LLC
// SPDX-License-Identifier: Apache-2.0

package server

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/invariant-solutions-ai/microservice-reference-platform/services/orders/internal/application/orders"
	"github.com/invariant-solutions-ai/microservice-reference-platform/services/orders/internal/persistence/memory"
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

// subjectAuthenticator treats the token as the caller's subject.
type subjectAuthenticator struct{}

func (subjectAuthenticator) Authenticate(_ context.Context, token string) (*auth.Identity, error) {
	return &auth.Identity{Subject: token, Scopes: []string{"orders/read", "orders/write"}}, nil
}

func TestOrdersAreVisibleOnlyToTheirOwner(t *testing.T) {
	repository := memory.NewOrderRepository()
	handler := NewHandler(orders.NewCreateOrder(repository, uuid.New, time.Now), orders.NewGetOrder(repository), nil, subjectAuthenticator{})
	send := func(method, path, subject, body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+subject)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		return rec
	}

	created := send("POST", "/orders", "user-a", `{"customerId":"bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb","items":[
		{"productId":"dddddddd-dddd-4ddd-8ddd-dddddddddddd","quantity":1},
		{"productId":"cccccccc-cccc-4ccc-8ccc-cccccccccccc","quantity":2}]}`)
	var order orderResponse
	if err := json.Unmarshal(created.Body.Bytes(), &order); err != nil || created.Code != http.StatusCreated {
		t.Fatalf("create = %d %s (%v)", created.Code, created.Body, err)
	}

	path := "/orders/" + order.OrderID.String()
	if own := send("GET", path, "user-a", ""); own.Code != http.StatusOK || own.Body.String() != created.Body.String() {
		t.Errorf("owner read = %d %s, want the created body %s", own.Code, own.Body, created.Body)
	}
	other := send("GET", path, "user-b", "")
	missing := send("GET", "/orders/"+uuid.NewString(), "user-b", "")
	if other.Code != http.StatusNotFound || other.Body.String() != missing.Body.String() {
		t.Errorf("other user's read = %d %s, want it to match a missing order: %s", other.Code, other.Body, missing.Body)
	}
}

type deadlineAuthenticator struct{ remaining time.Duration }

func (a *deadlineAuthenticator) Authenticate(ctx context.Context, _ string) (*auth.Identity, error) {
	deadline, _ := ctx.Deadline()
	a.remaining = time.Until(deadline)
	return nil, context.DeadlineExceeded
}

func TestAuthenticationTimeoutIsLoggedAndUnavailable(t *testing.T) {
	var logs bytes.Buffer
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewJSONHandler(&logs, nil)))
	t.Cleanup(func() { slog.SetDefault(previous) })

	authenticator := &deadlineAuthenticator{}
	req := httptest.NewRequest(http.MethodGet, "/orders/invalid", nil)
	req.Header.Set("Authorization", "Bearer secret-token")
	rec := httptest.NewRecorder()
	NewHandler(nil, nil, nil, authenticator).ServeHTTP(rec, req)
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want 503", rec.Code)
	}
	if authenticator.remaining <= 0 || authenticator.remaining > operationTimeout {
		t.Errorf("remaining time = %v, want within %v", authenticator.remaining, operationTimeout)
	}
	if !strings.Contains(logs.String(), "authentication failed") || strings.Contains(logs.String(), "secret-token") {
		t.Errorf("unexpected logs: %s", logs.String())
	}
}
