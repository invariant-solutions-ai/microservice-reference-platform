// Copyright 2026 Invariant Solutions LLC
// SPDX-License-Identifier: Apache-2.0

package routing

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httputil"
	"net/url"

	"github.com/invariant-solutions-ai/microservice-reference-platform/shared/service"
	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"
	"go.opentelemetry.io/otel/metric/noop"
)

// NewProxy creates a reverse proxy to the specified target URL.
func NewReverseProxy(
	target *url.URL,
) http.Handler {
	slog.Debug("Creating reverse proxy for target", "target", target.String())
	failures, err := otel.Meter("services/edge/routing").Int64Counter("edge.upstream.failures", metric.WithDescription("Edge upstream transport and HTTP 5xx failures"))
	if err != nil {
		otel.Handle(err)
		failures = noop.Int64Counter{}
	}
	return &httputil.ReverseProxy{
		Transport: otelhttp.NewTransport(http.DefaultTransport, otelhttp.WithMeterProvider(noop.NewMeterProvider())),
		Rewrite: func(req *httputil.ProxyRequest) {
			slog.DebugContext(req.In.Context(), "Rewriting request for proxy", "original_path", req.In.URL.Path, "target", target.String())
			req.SetURL(target)
			slog.DebugContext(req.Out.Context(), "Request URL set for proxy", "new_path", req.Out.URL.Path)
			req.SetXForwarded()
		},
		ModifyResponse: func(response *http.Response) error {
			if response.StatusCode >= 500 && response.StatusCode < 600 {
				failures.Add(response.Request.Context(), 1, metric.WithAttributes(attribute.String("failure.type", "http_5xx")))
			}
			return nil
		},
		ErrorHandler: func(w http.ResponseWriter, r *http.Request, err error) {
			// An oversized request body is a client error, not an upstream failure.
			var tooLarge *http.MaxBytesError
			if !errors.As(err, &tooLarge) {
				failures.Add(r.Context(), 1, metric.WithAttributes(attribute.String("failure.type", "transport")))
			}
			proxyErrorHandler(w, r, err)
		},
	}
}

func proxyErrorHandler(
	w http.ResponseWriter,
	r *http.Request,
	err error) {
	slog.ErrorContext(r.Context(), "Proxy error", "error", err)
	var tooLarge *http.MaxBytesError
	switch {
	case errors.As(err, &tooLarge):
		service.WriteProblem(w, http.StatusRequestEntityTooLarge, "request body too large")
	case errors.Is(err, context.DeadlineExceeded):
		service.WriteProblem(w, http.StatusGatewayTimeout, "upstream service timed out")
	default:
		service.WriteProblem(w, http.StatusBadGateway, "upstream service unavailable")
	}
}
