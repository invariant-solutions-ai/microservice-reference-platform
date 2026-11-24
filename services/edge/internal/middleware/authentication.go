// Copyright 2026 Invariant Solutions LLC
// SPDX-License-Identifier: Apache-2.0

package middleware

import (
	"context"
	"net/http"
	"strings"

	"github.com/invariant-solutions-ai/microservice-reference-platform/services/edge/internal/auth"
	"github.com/invariant-solutions-ai/microservice-reference-platform/shared/service"
)

type identityContextKey struct{}

type Authenticator interface {
	Authenticate(context.Context, string) (*auth.Identity, error)
}

func Authentication(
	authenticator Authenticator,
) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(
			func(w http.ResponseWriter, r *http.Request) {
				token, ok := bearerToken(
					r.Header.Get("Authorization"),
				)
				if !ok {
					writeUnauthorized(w, false)
					return
				}

				identity, err := authenticator.Authenticate(
					r.Context(),
					token,
				)
				if err != nil {
					writeUnauthorized(w, true)
					return
				}

				ctx := context.WithValue(
					r.Context(),
					identityContextKey{},
					identity,
				)

				next.ServeHTTP(
					w,
					r.WithContext(ctx),
				)
			},
		)
	}
}

func IdentityFromContext(
	ctx context.Context,
) (*auth.Identity, bool) {
	identity, ok := ctx.Value(
		identityContextKey{},
	).(*auth.Identity)

	return identity, ok
}

func bearerToken(
	header string,
) (string, bool) {
	scheme, token, ok := strings.Cut(
		strings.TrimSpace(header),
		" ",
	)
	if !ok {
		return "", false
	}

	if !strings.EqualFold(scheme, "Bearer") {
		return "", false
	}

	token = strings.TrimSpace(token)
	if token == "" {
		return "", false
	}

	return token, true
}

func writeUnauthorized(
	w http.ResponseWriter,
	invalidToken bool,
) {
	if invalidToken {
		w.Header().Set(
			"WWW-Authenticate",
			`Bearer error="invalid_token"`,
		)
	} else {
		w.Header().Set(
			"WWW-Authenticate",
			"Bearer",
		)
	}

	detail := "authentication required"
	if invalidToken {
		detail = "invalid bearer token"
	}
	service.WriteProblem(w, http.StatusUnauthorized, detail)
}
