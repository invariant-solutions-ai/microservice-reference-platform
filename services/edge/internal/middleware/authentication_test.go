// Copyright 2026 Invariant Solutions LLC
// SPDX-License-Identifier: Apache-2.0

package middleware

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestBearerToken(t *testing.T) {
	tests := []struct {
		name   string
		header string
		want   string
		ok     bool
	}{
		{name: "missing", header: "", ok: false},
		{name: "missing scheme", header: "token", ok: false},
		{name: "wrong scheme", header: "Basic token", ok: false},
		{name: "empty bearer", header: "Bearer ", ok: false},
		{name: "valid lowercase bearer", header: "bearer access-token", want: "access-token", ok: true},
		{name: "valid bearer", header: "Bearer access-token", want: "access-token", ok: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := bearerToken(tt.header)
			if got != tt.want || ok != tt.ok {
				t.Fatalf("bearerToken() = (%q, %v), want (%q, %v)", got, ok, tt.want, tt.ok)
			}
		})
	}
}

func TestWriteUnauthorizedMissingTokenUsesProblemDetails(t *testing.T) {
	rec := httptest.NewRecorder()

	writeUnauthorized(rec, false)

	assertUnauthorizedProblem(t, rec, false)
}

func TestWriteUnauthorizedInvalidTokenUsesProblemDetails(t *testing.T) {
	rec := httptest.NewRecorder()

	writeUnauthorized(rec, true)

	assertUnauthorizedProblem(t, rec, true)
}

func assertUnauthorizedProblem(t *testing.T, rec *httptest.ResponseRecorder, invalidToken bool) {
	t.Helper()

	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusUnauthorized)
	}
	if got := rec.Header().Get("Content-Type"); got != "application/problem+json" {
		t.Errorf("Content-Type = %q, want application/problem+json", got)
	}

	wantAuthenticate := "Bearer"
	if invalidToken {
		wantAuthenticate = `Bearer error="invalid_token"`
	}
	if got := rec.Header().Get("WWW-Authenticate"); got != wantAuthenticate {
		t.Errorf("WWW-Authenticate = %q, want %q", got, wantAuthenticate)
	}

	var problem struct {
		Title  string `json:"title"`
		Status int    `json:"status"`
		Detail string `json:"detail"`
	}
	if err := json.NewDecoder(rec.Body).Decode(&problem); err != nil {
		t.Fatalf("decode Problem Details: %v", err)
	}
	if problem.Title != http.StatusText(http.StatusUnauthorized) {
		t.Errorf("title = %q, want %q", problem.Title, http.StatusText(http.StatusUnauthorized))
	}
	if problem.Status != http.StatusUnauthorized {
		t.Errorf("status = %d, want %d", problem.Status, http.StatusUnauthorized)
	}
}
