// Copyright 2026 Invariant Solutions LLC
// SPDX-License-Identifier: Apache-2.0

package middleware

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/invariant-solutions-ai/microservice-reference-platform/services/edge/internal/auth"
	"github.com/invariant-solutions-ai/microservice-reference-platform/shared/identity"
)

type fakeTokenExchanger struct {
	subjectToken   string
	delegatedToken string
	err            error
}

func (f *fakeTokenExchanger) Exchange(
	_ context.Context,
	request auth.TokenExchangeRequest,
) (string, error) {
	f.subjectToken = request.SubjectToken

	if f.err != nil {
		return "", f.err
	}
	return f.delegatedToken, nil
}

type fakeAuthenticator struct{}

func (fakeAuthenticator) Authenticate(_ context.Context, _ string) (*identity.Identity, error) {
	return &identity.Identity{Subject: "user-123"}, nil
}

func TestDelegationReplacesAuthorizationHeader(
	t *testing.T,
) {
	exchanger := &fakeTokenExchanger{
		delegatedToken: "orders-token",
	}

	var gotAuthorization string

	next := http.HandlerFunc(
		func(w http.ResponseWriter, r *http.Request) {
			gotAuthorization = r.Header.Get(
				"Authorization",
			)

			w.WriteHeader(http.StatusOK)
		},
	)

	handler := Authentication(
		fakeAuthenticator{},
	)(
		Delegation(exchanger)(next),
	)

	req := httptest.NewRequest(
		http.MethodGet,
		"/api/orders/order-123",
		nil,
	)
	req.Header.Set(
		"Authorization",
		"Bearer edge-token",
	)

	rec := httptest.NewRecorder()

	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf(
			"status = %d, want %d; body = %s",
			rec.Code,
			http.StatusOK,
			rec.Body.String(),
		)
	}

	if exchanger.subjectToken != "edge-token" {
		t.Errorf(
			"subject token = %q, want %q",
			exchanger.subjectToken,
			"edge-token",
		)
	}

	if gotAuthorization != "Bearer orders-token" {
		t.Errorf(
			"Authorization = %q, want %q",
			gotAuthorization,
			"Bearer orders-token",
		)
	}

	if got := req.Header.Get("Authorization"); got != "Bearer edge-token" {
		t.Errorf(
			"original Authorization = %q, want %q",
			got,
			"Bearer edge-token",
		)
	}
}

func TestDelegationReturnsBadGatewayWhenExchangeFails(
	t *testing.T,
) {
	exchanger := &fakeTokenExchanger{
		err: errors.New("identity provider unavailable"),
	}

	nextCalled := false

	next := http.HandlerFunc(
		func(w http.ResponseWriter, _ *http.Request) {
			nextCalled = true
			w.WriteHeader(http.StatusOK)
		},
	)

	handler := Authentication(
		fakeAuthenticator{},
	)(
		Delegation(exchanger)(next),
	)

	req := httptest.NewRequest(
		http.MethodGet,
		"/api/orders/order-123",
		nil,
	)
	req.Header.Set(
		"Authorization",
		"Bearer edge-token",
	)

	rec := httptest.NewRecorder()

	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusBadGateway {
		t.Fatalf(
			"status = %d, want %d; body = %s",
			rec.Code,
			http.StatusBadGateway,
			rec.Body.String(),
		)
	}

	if nextCalled {
		t.Error("next handler was called after token exchange failed")
	}

	if got := rec.Header().Get("Content-Type"); got != "application/problem+json" {
		t.Errorf(
			"Content-Type = %q, want %q",
			got,
			"application/problem+json",
		)
	}
}
