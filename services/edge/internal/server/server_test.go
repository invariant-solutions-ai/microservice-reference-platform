// Copyright 2026 Invariant Solutions LLC
// SPDX-License-Identifier: Apache-2.0

package server

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/invariant-solutions-ai/microservice-reference-platform/shared/auth"
)

type countingExchanger struct{ calls int }

func (e *countingExchanger) Exchange(ctx context.Context, _ auth.TokenExchangeRequest) (string, error) {
	e.calls++
	return "delegated", ctx.Err()
}

type failingAuthenticator struct{}

func (failingAuthenticator) Authenticate(context.Context, string) (*auth.Identity, error) {
	return nil, errors.New("key server unavailable")
}

func newRequest(method, path string, body io.Reader) *http.Request {
	req := httptest.NewRequest(method, path, body)
	req.Header.Set("Authorization", "Bearer secret-token")
	return req
}

func startUpstream(t *testing.T, handler http.HandlerFunc) *url.URL {
	t.Helper()
	upstream := httptest.NewServer(handler)
	t.Cleanup(upstream.Close)
	target, err := url.Parse(upstream.URL)
	if err != nil {
		t.Fatal(err)
	}
	return target
}

func TestRoutesExchangeTokensOnlyWhenMatched(t *testing.T) {
	target := startUpstream(t, func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) })
	for _, tt := range []struct {
		method, path, pattern string
		status, exchanges     int
	}{
		{"GET", "/api/v1/orders/1", "GET /api/v1/orders/{orderId}", http.StatusNoContent, 1},
		{"POST", "/api/v1/orders", "POST /api/v1/orders", http.StatusNoContent, 1},
		{"GET", "/api/v1/unknown", "", http.StatusNotFound, 0},
		{"DELETE", "/api/v1/orders/1", "", http.StatusMethodNotAllowed, 0},
	} {
		t.Run(tt.method+" "+tt.path, func(t *testing.T) {
			exchanger := &countingExchanger{}
			req := newRequest(tt.method, tt.path, nil)
			rec := httptest.NewRecorder()
			NewHandler(target, testAuthenticator{}, exchanger).ServeHTTP(rec, req)
			if rec.Code != tt.status || req.Pattern != tt.pattern || exchanger.calls != tt.exchanges {
				t.Fatalf("status = %d, pattern = %q, exchanges = %d; want %d, %q, %d",
					rec.Code, req.Pattern, exchanger.calls, tt.status, tt.pattern, tt.exchanges)
			}
		})
	}
}

func TestHungUpstreamReturnsGatewayTimeout(t *testing.T) {
	release := make(chan struct{})
	target := startUpstream(t, func(http.ResponseWriter, *http.Request) { <-release })
	t.Cleanup(func() { close(release) })

	ctx, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
	defer cancel()
	rec := httptest.NewRecorder()
	NewHandler(target, testAuthenticator{}, &countingExchanger{}).ServeHTTP(rec, newRequest("GET", "/api/v1/orders/1", nil).WithContext(ctx))
	if rec.Code != http.StatusGatewayTimeout || rec.Header().Get("Content-Type") != "application/problem+json" {
		t.Fatalf("status = %d, Content-Type = %q", rec.Code, rec.Header().Get("Content-Type"))
	}
}

func TestTokenExchangeTimeoutReturnsGatewayTimeout(t *testing.T) {
	ctx, cancel := context.WithDeadline(t.Context(), time.Now().Add(-time.Second))
	defer cancel()
	rec := httptest.NewRecorder()
	NewHandler(&url.URL{}, testAuthenticator{}, &countingExchanger{}).ServeHTTP(rec, newRequest("GET", "/api/v1/orders/1", nil).WithContext(ctx))
	if rec.Code != http.StatusGatewayTimeout {
		t.Fatalf("status = %d, want 504", rec.Code)
	}
}

func TestOversizedBodyIsRejected(t *testing.T) {
	target := startUpstream(t, func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
		w.WriteHeader(http.StatusCreated)
	})
	for _, tt := range []struct {
		name    string
		size    int
		chunked bool
		status  int
	}{
		{"at limit", maxRequestBody, false, http.StatusCreated},
		{"declared length", maxRequestBody + 1, false, http.StatusRequestEntityTooLarge},
		{"unknown length", maxRequestBody + 1, true, http.StatusRequestEntityTooLarge},
	} {
		t.Run(tt.name, func(t *testing.T) {
			req := newRequest("POST", "/api/v1/orders", strings.NewReader(strings.Repeat("a", tt.size)))
			if tt.chunked {
				req.ContentLength = -1
			}
			rec := httptest.NewRecorder()
			NewHandler(target, testAuthenticator{}, &countingExchanger{}).ServeHTTP(rec, req)
			if rec.Code != tt.status {
				t.Fatalf("status = %d, want %d", rec.Code, tt.status)
			}
		})
	}
}

func TestAuthenticationFailureIsLoggedWithoutToken(t *testing.T) {
	var logs bytes.Buffer
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewJSONHandler(&logs, nil)))
	t.Cleanup(func() { slog.SetDefault(previous) })

	rec := httptest.NewRecorder()
	NewHandler(&url.URL{}, failingAuthenticator{}, &countingExchanger{}).ServeHTTP(rec, newRequest("GET", "/api/v1/orders/1", nil))
	if rec.Code != http.StatusUnauthorized || !strings.Contains(logs.String(), "key server unavailable") {
		t.Fatalf("status = %d, logs = %s", rec.Code, logs.String())
	}
	if strings.Contains(logs.String(), "secret-token") || strings.Contains(rec.Body.String(), "key server") {
		t.Fatal("token was logged or the failure reason was returned")
	}
}
