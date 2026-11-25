// Copyright 2026 Invariant Solutions LLC
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	awsconfig "github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/cognitoidentityprovider"
	"github.com/coreos/go-oidc/v3/oidc"
	"github.com/invariant-solutions-ai/microservice-reference-platform/services/edge/internal/auth/cognito"
	"github.com/invariant-solutions-ai/microservice-reference-platform/services/edge/internal/config"
	"github.com/invariant-solutions-ai/microservice-reference-platform/services/edge/internal/server"
	"github.com/invariant-solutions-ai/microservice-reference-platform/shared/service"
)

func main() {
	dotenvErr := service.LoadDotEnv()

	// Read the edge address and upstream Orders service URL.
	cfg, err := config.Load()
	level := service.NewLogger(cfg.ServiceName)
	if dotenvErr != nil {
		slog.Warn(".env file not loaded")
	}
	if err != nil {
		slog.Error("failed to load config", "error", err)
		os.Exit(1)
	}

	level.Set(cfg.LogLevel)

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	issuer, err := url.Parse(cfg.OIDCIssuer)
	if err != nil || issuer.Scheme != "https" || issuer.Host == "" || issuer.RawQuery != "" || issuer.Fragment != "" {
		slog.Error("OIDC_ISSUER must be an absolute HTTPS URL without query or fragment")
		os.Exit(1)
	}
	keys := oidc.NewRemoteKeySet(
		oidc.ClientContext(context.Background(), &http.Client{Timeout: 10 * time.Second}),
		strings.TrimRight(cfg.OIDCIssuer, "/")+"/.well-known/jwks.json",
	)
	authenticator, err := cognito.NewAuthenticator(cfg.OIDCIssuer, cfg.OIDCClientID, keys)
	if err != nil {
		slog.Error("failed to create authenticator", "error", err)
		os.Exit(1)
	}

	awsCfg, err := awsconfig.LoadDefaultConfig(ctx)
	if err != nil || awsCfg.Region == "" {
		slog.Error("AWS configuration requires a region", "error", err)
		os.Exit(1)
	}
	client := cognitoidentityprovider.NewFromConfig(awsCfg)
	actor, err := cognito.NewTokenProvider(client, cfg.OIDCActorClientID, cfg.OIDCActorClientSecret, nil)
	if err != nil {
		slog.Error("failed to create actor token provider", "error", err)
		os.Exit(1)
	}
	tokenExchanger, err := cognito.NewTokenExchanger(client, actor, cfg.OIDCExchangeClientID, cfg.OIDCClientSecret, cfg.OIDCAudience, cfg.OIDCScopes)
	if err != nil {
		slog.Error("failed to create token exchanger", "error", err)
		os.Exit(1)
	}

	handler := server.NewHandler(
		cfg.OrdersURL,
		authenticator,
		tokenExchanger,
	)
	if err := service.Run(cfg.ServiceName, cfg.Addr, handler); err != nil {
		slog.Error("failed to run the application", "error", err)
		os.Exit(1)
	}
}
