// Copyright 2026 Invariant Solutions LLC
// SPDX-License-Identifier: Apache-2.0

package service

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/invariant-solutions-ai/microservice-reference-platform/shared/observability"
	"github.com/joho/godotenv"
	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"
	"go.opentelemetry.io/otel/metric/noop"
)

const (
	shutdownTimeout = 10 * time.Second
	readTimeout     = 5 * time.Second
	writeTimeout    = 10 * time.Second
	// requestTimeout bounds handler work. It is shorter than writeTimeout, which
	// does not cancel handlers, so that a timeout response can still be sent.
	requestTimeout = 8 * time.Second
	// idleTimeout exceeds the 90-second idle timeout of http.DefaultTransport so
	// that a calling service closes idle connections first.
	idleTimeout = 120 * time.Second
)

func NewLogger(serviceName string) *slog.LevelVar {
	logger, level := newLogger(serviceName, os.Stdout)
	slog.SetDefault(logger)
	return level
}

func newLogger(serviceName string, output io.Writer) (*slog.Logger, *slog.LevelVar) {
	level := new(slog.LevelVar)
	level.Set(slog.LevelInfo)
	logger := slog.New(
		traceHandler{Handler: slog.NewJSONHandler(
			output,
			&slog.HandlerOptions{Level: level},
		)},
	).With("service", serviceName)

	for _, field := range []struct {
		env string
		key string
	}{
		{env: "SERVICE_VERSION", key: "service_version"},
		{env: "DEPLOYMENT_ENVIRONMENT", key: "deployment_environment"},
		{env: "POD_UID", key: "service_instance_id"},
		{env: "POD_NAME", key: "k8s_pod_name"},
		{env: "POD_NAMESPACE", key: "k8s_namespace_name"},
		{env: "NODE_NAME", key: "k8s_node_name"},
	} {
		if value := os.Getenv(field.env); value != "" {
			logger = logger.With(field.key, value)
		}
	}
	return logger, level
}

func LoadDotEnv() error {
	return godotenv.Load()
}

func ParseLogLevel(level string) slog.Level {
	switch level {
	case "debug":
		return slog.LevelDebug
	case "info":
		return slog.LevelInfo
	case "warn":
		return slog.LevelWarn
	case "error":
		return slog.LevelError
	default:
		return slog.LevelInfo
	}
}

func Health(w http.ResponseWriter, r *http.Request) {
	slog.DebugContext(r.Context(), "Health check requested")
	w.WriteHeader(http.StatusOK)
}

func Ready(w http.ResponseWriter, r *http.Request) {
	slog.DebugContext(r.Context(), "Readiness check requested")
	w.WriteHeader(http.StatusOK)
}

// RunWorker runs a process without an HTTP server until work returns. The context
// passed to work is canceled on an interrupt or termination signal.
func RunWorker(serviceName string, work func(context.Context) error) error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	stopTelemetry, err := startTelemetry(ctx, serviceName)
	if err != nil {
		return err
	}
	defer stopTelemetry()

	return work(ctx)
}

func startTelemetry(ctx context.Context, serviceName string) (func(), error) {
	shutdown, err := observability.Setup(ctx, serviceName)
	if err != nil {
		return nil, fmt.Errorf("setup telemetry: %w", err)
	}
	return func() {
		ctx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
		defer cancel()
		if err := shutdown(ctx); err != nil {
			slog.Error("failed to shutdown telemetry", "error", err)
		}
	}, nil
}

// Run serves handler until an interrupt or termination signal.
func Run(serviceName, addr string, handler http.Handler) error {
	ctx, stop := signal.NotifyContext(
		context.Background(),
		os.Interrupt,
		syscall.SIGTERM,
	)
	defer stop()

	stopTelemetry, err := startTelemetry(ctx, serviceName)
	if err != nil {
		return err
	}
	defer stopTelemetry()

	server := newHTTPServer(serviceName, addr, handler)
	serverErrors := make(chan error, 1)

	go func() {
		slog.Info("Starting server on", "addr", addr)
		serverErrors <- server.ListenAndServe()
	}()

	select {
	case err := <-serverErrors:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return err
	case <-ctx.Done():
		stop()
	}

	shutdownCtx, cancel := context.WithTimeout(
		context.Background(),
		shutdownTimeout,
	)
	defer cancel()

	if err := server.Shutdown(shutdownCtx); err != nil {
		return fmt.Errorf("shut down HTTP server: %w", err)
	}

	err = <-serverErrors
	if err != nil && !errors.Is(err, http.ErrServerClosed) {
		return fmt.Errorf("serve HTTP during shutdown: %w", err)
	}

	slog.Info(serviceName + " service stopped")
	return nil
}

func newHTTPServer(serviceName, addr string, handler http.Handler) *http.Server {
	return &http.Server{
		Addr:           addr,
		Handler:        otelhttp.NewHandler(withTimeout(requestTimeout, logRequests(handler)), serviceName, otelhttp.WithMeterProvider(noop.NewMeterProvider())),
		ReadTimeout:    readTimeout,
		WriteTimeout:   writeTimeout,
		IdleTimeout:    idleTimeout,
		MaxHeaderBytes: 1 << 20,
	}
}

// withTimeout cancels the request context after timeout. Handlers are responsible
// for writing the response when their work is canceled.
func withTimeout(timeout time.Duration, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), timeout)
		defer cancel()
		request := r.WithContext(ctx)
		// Expose the matched route to outer instrumentation.
		defer func() { r.Pattern = request.Pattern }()
		next.ServeHTTP(w, request)
	})
}
