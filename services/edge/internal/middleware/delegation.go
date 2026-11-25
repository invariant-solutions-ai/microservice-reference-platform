// Copyright 2026 Invariant Solutions LLC
// SPDX-License-Identifier: Apache-2.0

package middleware

import (
	"log/slog"
	"net/http"

	"github.com/invariant-solutions-ai/microservice-reference-platform/services/edge/internal/auth"
)

func Delegation(
	exchanger auth.TokenExchanger,
) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(
			func(w http.ResponseWriter, r *http.Request) {
				subjectToken, ok := accessTokenFromContext(
					r.Context(),
				)
				if !ok {
					slog.ErrorContext(
						r.Context(),
						"authenticated access token missing from context",
					)

					writeDelegationProblem(w)
					return
				}

				delegatedToken, err := exchanger.Exchange(
					r.Context(),
					auth.TokenExchangeRequest{
						SubjectToken: subjectToken,
					},
				)
				if err != nil {
					slog.ErrorContext(
						r.Context(),
						"failed to acquire delegated access token",
						"error",
						err,
					)

					writeDelegationProblem(w)
					return
				}

				if delegatedToken == "" {
					slog.ErrorContext(
						r.Context(),
						"token exchange returned an empty access token",
					)

					writeDelegationProblem(w)
					return
				}

				request := r.Clone(r.Context())

				request.Header.Set(
					"Authorization",
					"Bearer "+delegatedToken,
				)

				next.ServeHTTP(
					w,
					request,
				)
			},
		)
	}
}

func writeDelegationProblem(
	w http.ResponseWriter,
) {
	w.Header().Set(
		"Content-Type",
		"application/problem+json",
	)
	w.WriteHeader(http.StatusBadGateway)

	_, _ = w.Write(
		[]byte(
			`{"title":"Bad Gateway","status":502,"detail":"unable to authenticate with the downstream service"}` +
				"\n",
		),
	)
}
