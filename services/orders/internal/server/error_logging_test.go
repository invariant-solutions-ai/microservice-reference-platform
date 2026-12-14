// Copyright 2026 Invariant Solutions LLC
// SPDX-License-Identifier: Apache-2.0

package server

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/invariant-solutions-ai/microservice-reference-platform/services/orders/internal/domain/order"
)

func TestUnexpectedOrderErrorsAreLoggedButNotReturned(t *testing.T) {
	var logs bytes.Buffer
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewJSONHandler(&logs, nil)))
	t.Cleanup(func() { slog.SetDefault(previous) })

	for _, tt := range []struct {
		name   string
		handle func(context.Context, http.ResponseWriter, error)
	}{
		{"read", handleGetOrderError},
		{"write", handleCreateOrderError},
	} {
		t.Run(tt.name, func(t *testing.T) {
			logs.Reset()
			response := httptest.NewRecorder()
			tt.handle(t.Context(), response, errors.New("database unavailable"))
			if response.Code != http.StatusInternalServerError {
				t.Fatalf("status = %d, want 500", response.Code)
			}
			if !strings.Contains(logs.String(), "database unavailable") {
				t.Fatalf("missing underlying error in log: %s", logs.String())
			}
			if strings.Contains(response.Body.String(), "database unavailable") {
				t.Fatal("response exposed the underlying error")
			}
		})
	}
}

func TestExpectedOrderErrorIsNotLoggedAsFailure(t *testing.T) {
	var logs bytes.Buffer
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewJSONHandler(&logs, nil)))
	t.Cleanup(func() { slog.SetDefault(previous) })
	response := httptest.NewRecorder()
	handleGetOrderError(t.Context(), response, order.ErrOrderNotFound)
	if response.Code != http.StatusNotFound || logs.Len() != 0 {
		t.Fatalf("status = %d, logs = %s", response.Code, logs.String())
	}
}

func TestDatabaseTimeoutReturnsServiceUnavailable(t *testing.T) {
	err := fmt.Errorf("select order: %w", context.DeadlineExceeded)
	for _, handle := range []func(context.Context, http.ResponseWriter, error){handleGetOrderError, handleCreateOrderError} {
		response := httptest.NewRecorder()
		handle(t.Context(), response, err)
		if response.Code != http.StatusServiceUnavailable {
			t.Errorf("status = %d, want 503", response.Code)
		}
	}
}
