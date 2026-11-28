// Copyright 2026 Invariant Solutions LLC
// SPDX-License-Identifier: Apache-2.0

package service

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"time"

	"github.com/felixge/httpsnoop"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"
	"go.opentelemetry.io/otel/metric/noop"
	"go.opentelemetry.io/otel/trace"
)

type traceHandler struct {
	slog.Handler
}

func (h traceHandler) Handle(ctx context.Context, record slog.Record) error {
	spanContext := trace.SpanContextFromContext(ctx)
	if spanContext.IsValid() {
		record.AddAttrs(
			slog.String("trace_id", spanContext.TraceID().String()),
			slog.String("span_id", spanContext.SpanID().String()),
		)
	}
	return h.Handler.Handle(ctx, record)
}

func (h traceHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	return traceHandler{Handler: h.Handler.WithAttrs(attrs)}
}

func (h traceHandler) WithGroup(name string) slog.Handler {
	return traceHandler{Handler: h.Handler.WithGroup(name)}
}

func logRequests(next http.Handler) http.Handler {
	meter := otel.Meter("shared/service")
	requests, err := meter.Int64Counter("http.server.request.count", metric.WithDescription("Number of HTTP server requests"))
	if err != nil {
		otel.Handle(err)
		requests = noop.Int64Counter{}
	}
	duration, err := meter.Float64Histogram("http.server.request.duration", metric.WithUnit("s"), metric.WithDescription("HTTP server request duration"),
		metric.WithExplicitBucketBoundaries(0.005, 0.01, 0.025, 0.05, 0.075, 0.1, 0.25, 0.5, 0.75, 1, 2.5, 5, 7.5, 10))
	if err != nil {
		otel.Handle(err)
		duration = noop.Float64Histogram{}
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		status := 0
		completed := false
		defer func() {
			outcome := "aborted"
			if completed {
				switch {
				case status >= 500:
					outcome = "server_error"
				case status >= 400:
					outcome = "client_error"
				default:
					outcome = "success"
				}
			}
			attrs := []attribute.KeyValue{
				attribute.String("http.request.method", metricHTTPMethod(r.Method)),
				attribute.String("result", outcome),
			}
			if status != 0 {
				attrs = append(attrs, attribute.Int("http.response.status_code", status))
			}
			if r.Pattern != "" {
				attrs = append(attrs, attribute.String("http.route", r.Pattern))
			}
			requests.Add(r.Context(), 1, metric.WithAttributes(attrs...))
			duration.Record(r.Context(), time.Since(start).Seconds(), metric.WithAttributes(attrs...))
		}()
		setOK := func() {
			if status == 0 {
				status = http.StatusOK
			}
		}
		wrapped := httpsnoop.Wrap(w, httpsnoop.Hooks{
			WriteHeader: func(next httpsnoop.WriteHeaderFunc) httpsnoop.WriteHeaderFunc {
				return func(code int) {
					if status == 0 && (code >= 200 || code == http.StatusSwitchingProtocols) {
						status = code
					}
					next(code)
				}
			},
			Write: func(next httpsnoop.WriteFunc) httpsnoop.WriteFunc {
				return func(b []byte) (int, error) {
					setOK()
					return next(b)
				}
			},
			Flush: func(next httpsnoop.FlushFunc) httpsnoop.FlushFunc {
				return func() {
					setOK()
					next()
				}
			},
			FlushError: func(next httpsnoop.FlushErrorFunc) httpsnoop.FlushErrorFunc {
				return func() error {
					setOK()
					return next()
				}
			},
			ReadFrom: func(next httpsnoop.ReadFromFunc) httpsnoop.ReadFromFunc {
				return func(src io.Reader) (int64, error) {
					setOK()
					return next(src)
				}
			},
			WriteString: func(next httpsnoop.WriteStringFunc) httpsnoop.WriteStringFunc {
				return func(s string) (int, error) {
					setOK()
					return next(s)
				}
			},
		})
		next.ServeHTTP(wrapped, r)
		setOK()
		completed = true
		route := r.Pattern
		if route == "" {
			route = r.URL.Path
		}
		slog.InfoContext(r.Context(), "HTTP request completed",
			"method", r.Method,
			"route", route,
			"status", status,
			"duration_ms", float64(time.Since(start))/float64(time.Millisecond),
		)
	})
}

func metricHTTPMethod(method string) string {
	switch method {
	case http.MethodGet, http.MethodHead, http.MethodPost, http.MethodPut,
		http.MethodPatch, http.MethodDelete, http.MethodConnect, http.MethodOptions,
		http.MethodTrace:
		return method
	default:
		return "_OTHER"
	}
}
