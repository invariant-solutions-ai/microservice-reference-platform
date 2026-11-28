// Copyright 2026 Invariant Solutions LLC
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
	"github.com/google/uuid"
	"github.com/invariant-solutions-ai/microservice-reference-platform/services/orders/internal/application/orders"
	"github.com/invariant-solutions-ai/microservice-reference-platform/services/orders/internal/config"
	"github.com/invariant-solutions-ai/microservice-reference-platform/services/orders/internal/persistence/postgres"
	"github.com/invariant-solutions-ai/microservice-reference-platform/services/orders/internal/server"
	"github.com/invariant-solutions-ai/microservice-reference-platform/shared/auth"
	"github.com/invariant-solutions-ai/microservice-reference-platform/shared/auth/cognito"
	"github.com/invariant-solutions-ai/microservice-reference-platform/shared/auth/fake"
	"github.com/invariant-solutions-ai/microservice-reference-platform/shared/service"
	"github.com/jackc/pgx/v5/pgxpool"
)

func main() {
	local := flag.Bool("local", false, "run with local-only fake authentication")
	flag.Parse()
	if err := run(*local); err != nil {
		slog.Error("failed to run the application", "error", err)
		os.Exit(1)
	}
}

func run(local bool) error {
	dotenvErr := service.LoadDotEnv()
	if local {
		for name, value := range map[string]string{
			"DEPLOYMENT_ENVIRONMENT": "local",
			"ORDERS_TOKEN_MODE":      "fake",
			"ORDERS_ADDR":            "127.0.0.1:8081",
			"ORDERS_FAKE_JWKS_URL":   "http://127.0.0.1:8080/.well-known/jwks.json",
		} {
			if err := os.Setenv(name, value); err != nil {
				return fmt.Errorf("configure local mode: %w", err)
			}
		}
	}

	cfg, err := config.Load()
	level := service.NewLogger(cfg.ServiceName)
	if dotenvErr != nil {
		slog.Warn(".env file not loaded")
	}
	if err != nil {
		return fmt.Errorf("load config: %w", err)
	}

	level.Set(cfg.LogLevel)

	authenticator, err := newAuthenticator(cfg)
	if err != nil {
		return fmt.Errorf("create authenticator: %w", err)
	}

	pool, err := pgxpool.New(context.Background(), cfg.DatabaseURL)
	if err != nil {
		return errors.New("failed to configure PostgreSQL pool")
	}
	defer pool.Close()

	return service.Run(cfg.ServiceName, cfg.Addr, newHandler(pool, authenticator))
}

func newHandler(pool *pgxpool.Pool, authenticator auth.Authenticator) http.Handler {
	repository := postgres.NewOrderRepository(pool)
	createOrder := orders.NewCreateOrder(repository, uuid.New, time.Now)
	getOrder := orders.NewGetOrder(repository)
	return server.NewHandler(createOrder, getOrder, repository.Ping, authenticator)
}

func newAuthenticator(cfg config.Config) (auth.Authenticator, error) {
	issuer, clientID, audience, jwksURL := cfg.OIDCIssuer, cfg.OIDCExchangeClientID, cfg.OIDCAudience, ""
	switch cfg.TokenMode {
	case "cognito":
		parsed, err := url.Parse(issuer)
		if err != nil || parsed.Scheme != "https" || parsed.Host == "" || parsed.User != nil || parsed.RawQuery != "" || parsed.Fragment != "" {
			return nil, errors.New("OIDC_ISSUER must be an absolute HTTPS URL without credentials, query or fragment")
		}
		jwksURL = strings.TrimRight(issuer, "/") + "/.well-known/jwks.json"
	case "fake":
		issuer, clientID, audience, jwksURL = fake.Issuer, fake.ClientID, fake.Audience, cfg.FakeJWKSURL
		slog.Warn("using local fake token verification; not suitable for deployed environments")
	default:
		return nil, errors.New("invalid token mode")
	}
	ctx := oidc.ClientContext(context.Background(), &http.Client{Timeout: 10 * time.Second})
	return cognito.NewDelegatedAuthenticator(issuer, clientID, audience, oidc.NewRemoteKeySet(ctx, jwksURL))
}
