// Copyright 2026 Invariant Solutions LLC
// SPDX-License-Identifier: Apache-2.0

package middleware

import (
	"context"
	"errors"
	"log/slog"
	"net/http"

	"github.com/invariant-solutions-ai/microservice-reference-platform/shared/auth"
	"github.com/invariant-solutions-ai/microservice-reference-platform/shared/service"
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

					if errors.Is(err, context.DeadlineExceeded) {
						service.WriteProblem(w, http.StatusGatewayTimeout, "downstream authentication timed out")
						return
					}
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

func writeDelegationProblem(w http.ResponseWriter) {
	service.WriteProblem(w, http.StatusBadGateway, "unable to authenticate with the downstream service")
}
