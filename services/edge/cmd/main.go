// Copyright 2026 Invariant Solutions LLC
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"crypto"
	"flag"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	awsconfig "github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/cognitoidentityprovider"
	"github.com/coreos/go-oidc/v3/oidc"
	"github.com/invariant-solutions-ai/microservice-reference-platform/services/edge/internal/config"
	"github.com/invariant-solutions-ai/microservice-reference-platform/services/edge/internal/localauth"
	"github.com/invariant-solutions-ai/microservice-reference-platform/services/edge/internal/server"
	"github.com/invariant-solutions-ai/microservice-reference-platform/shared/auth"
	"github.com/invariant-solutions-ai/microservice-reference-platform/shared/auth/cognito"
	"github.com/invariant-solutions-ai/microservice-reference-platform/shared/auth/fake"
	"github.com/invariant-solutions-ai/microservice-reference-platform/shared/service"
)

func main() {
	local := flag.Bool("local", false, "run with local-only fake authentication")
	flag.Parse()
	dotenvErr := service.LoadDotEnv()
	if *local {
		for name, value := range map[string]string{
			"DEPLOYMENT_ENVIRONMENT": "local",
			"EDGE_TOKEN_MODE":        "fake",
			"EDGE_LOCAL_CLIENT_AUTH": "fake",
			"EDGE_ADDR":              "127.0.0.1:8080",
			"ORDERS_URL":             "http://127.0.0.1:8081",
		} {
			if err := os.Setenv(name, value); err != nil {
				slog.Error("failed to configure local mode", "error", err)
				os.Exit(1)
			}
		}
	}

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

	authenticator, err := newAuthenticator(cfg)
	if err != nil {
		slog.Error("failed to create authenticator", "error", err)
		os.Exit(1)
	}

	tokenExchanger, err := newTokenExchanger(ctx, cfg)
	if err != nil {
		slog.Error("failed to create token exchanger", "error", err)
		os.Exit(1)
	}
	if cfg.TokenMode == "fake" {
		slog.Warn("using fake token exchange; not suitable for deployed environments")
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

func newAuthenticator(cfg config.Config) (auth.Authenticator, error) {
	if cfg.LocalClientAuth {
		path, err := localauth.KeyPath()
		if err != nil {
			return nil, err
		}
		key, err := localauth.LoadOrCreateKey(path)
		if err != nil {
			return nil, err
		}
		slog.Warn("using local fake client authentication; not suitable for deployed environments")
		return cognito.NewAuthenticator(fake.Issuer, localauth.ClientID, &oidc.StaticKeySet{
			PublicKeys: []crypto.PublicKey{&key.PublicKey},
		})
	}
	issuer, err := url.Parse(cfg.OIDCIssuer)
	if err != nil || issuer.Scheme != "https" || issuer.Host == "" || issuer.RawQuery != "" || issuer.Fragment != "" {
		return nil, fmt.Errorf("OIDC_ISSUER must be an absolute HTTPS URL without query or fragment")
	}
	keys := oidc.NewRemoteKeySet(
		oidc.ClientContext(context.Background(), &http.Client{Timeout: 10 * time.Second}),
		strings.TrimRight(cfg.OIDCIssuer, "/")+"/.well-known/jwks.json",
	)
	return cognito.NewAuthenticator(cfg.OIDCIssuer, cfg.OIDCClientID, keys)
}

func newTokenExchanger(ctx context.Context, cfg config.Config) (auth.TokenExchanger, error) {
	switch cfg.TokenMode {
	case "fake":
		return fake.NewTokenExchanger()
	case "cognito":
		awsCfg, err := awsconfig.LoadDefaultConfig(ctx)
		if err != nil {
			return nil, fmt.Errorf("load AWS configuration: %w", err)
		}
		if awsCfg.Region == "" {
			return nil, fmt.Errorf("AWS configuration requires a region")
		}
		client := cognitoidentityprovider.NewFromConfig(awsCfg)
		actor, err := cognito.NewTokenProvider(client, cfg.OIDCActorClientID, cfg.OIDCActorClientSecret, nil)
		if err != nil {
			return nil, fmt.Errorf("create actor token provider: %w", err)
		}
		return cognito.NewTokenExchanger(client, actor, cfg.OIDCExchangeClientID, cfg.OIDCClientSecret, cfg.OIDCAudience, cfg.OIDCScopes)
	default:
		return nil, fmt.Errorf("invalid token mode %q", cfg.TokenMode)
	}
}
