// Copyright 2026 Invariant Solutions LLC
// SPDX-License-Identifier: Apache-2.0

package service

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestWriteProblem(t *testing.T) {
	rec := httptest.NewRecorder()

	WriteProblem(
		rec,
		http.StatusUnauthorized,
		"authentication required",
	)

	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusUnauthorized)
	}
	if got := rec.Header().Get("Content-Type"); got != "application/problem+json" {
		t.Errorf("Content-Type = %q, want application/problem+json", got)
	}

	var problem ProblemDetails
	if err := json.NewDecoder(rec.Body).Decode(&problem); err != nil {
		t.Fatalf("decode Problem Details: %v", err)
	}
	if problem.Title != http.StatusText(http.StatusUnauthorized) {
		t.Errorf("title = %q, want %q", problem.Title, http.StatusText(http.StatusUnauthorized))
	}
	if problem.Status != http.StatusUnauthorized {
		t.Errorf("status = %d, want %d", problem.Status, http.StatusUnauthorized)
	}
	if problem.Detail != "authentication required" {
		t.Errorf("detail = %q, want %q", problem.Detail, "authentication required")
	}
}
