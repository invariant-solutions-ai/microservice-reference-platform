// Copyright 2026 Invariant Solutions LLC
// SPDX-License-Identifier: Apache-2.0

package config

import (
	"fmt"
	"log/slog"
	"net"
	"net/url"
	"os"
	"strings"

	"github.com/invariant-solutions-ai/microservice-reference-platform/shared/service"
)

const (
	defaultEdgePort    = ":8080"
	defaultServiceName = "edge"
)

type Config struct {
	ServiceName           string
	Addr                  string
	OrdersURL             *url.URL
	OIDCIssuer            string
	OIDCClientID          string
	OIDCExchangeClientID  string
	OIDCClientSecret      string
	OIDCActorClientID     string
	OIDCActorClientSecret string
	OIDCAudience          string
	OIDCScopes            []string
	AWSRegion             string
	TokenMode             string
	LocalClientAuth       bool
	LogLevel              slog.Level
}

func Load() (Config, error) {
	serviceName := os.Getenv("EDGE_SERVICE_NAME")
	if serviceName == "" {
		serviceName = defaultServiceName
	}
	cfg := Config{ServiceName: serviceName}
	addr := os.Getenv("EDGE_ADDR")
	if addr == "" {
		addr = defaultEdgePort
	}
	slog.Debug("EDGE_ADDR", "value", addr)
	value := os.Getenv("ORDERS_URL")
	if value == "" {
		return cfg, fmt.Errorf(
			"ORDERS_URL is required",
		)
	}
	slog.Debug("ORDERS_URL", "value", value)

	ordersURL, err := url.Parse(value)
	if err != nil {
		return cfg, fmt.Errorf(
			"parse ORDERS_URL: %w",
			err,
		)
	}
	slog.Debug("Parsed ORDERS_URL", "value", ordersURL.String())
	if ordersURL.Scheme == "" ||
		ordersURL.Host == "" {
		return cfg, fmt.Errorf(
			"ORDERS_URL must be an absolute URL",
		)
	}

	tokenMode := strings.TrimSpace(os.Getenv("EDGE_TOKEN_MODE"))
	if tokenMode == "" {
		tokenMode = "cognito"
	}
	if tokenMode != "cognito" && tokenMode != "fake" {
		return cfg, fmt.Errorf("EDGE_TOKEN_MODE must be cognito or fake")
	}
	localClientAuth := os.Getenv("EDGE_LOCAL_CLIENT_AUTH")
	if localClientAuth != "" && localClientAuth != "fake" {
		return cfg, fmt.Errorf("EDGE_LOCAL_CLIENT_AUTH must be empty or fake")
	}
	if localClientAuth == "fake" {
		host, _, err := net.SplitHostPort(addr)
		ip := net.ParseIP(host)
		// A container cannot listen on its own loopback address and be reachable
		// from the host, so Compose opts out and publishes on host loopback.
		allowNonLoopback := os.Getenv("EDGE_LOCAL_ALLOW_NON_LOOPBACK") == "true"
		if os.Getenv("DEPLOYMENT_ENVIRONMENT") != "local" || tokenMode != "fake" ||
			(!allowNonLoopback && (err != nil || ip == nil || !ip.IsLoopback())) {
			return cfg, fmt.Errorf("fake EDGE_LOCAL_CLIENT_AUTH requires local environment, fake exchange, and a loopback EDGE_ADDR (or EDGE_LOCAL_ALLOW_NON_LOOPBACK=true in a container published only on loopback)")
		}
	}
	oidcIssuer := os.Getenv("OIDC_ISSUER")
	oidcClientID := os.Getenv("OIDC_CLIENT_ID")
	if localClientAuth != "fake" {
		if oidcIssuer == "" {
			return cfg, fmt.Errorf("OIDC_ISSUER is required")
		}
		if oidcClientID == "" {
			return cfg, fmt.Errorf("OIDC_CLIENT_ID is required")
		}
	}
	if tokenMode == "fake" {
		if os.Getenv("DEPLOYMENT_ENVIRONMENT") != "local" {
			return cfg, fmt.Errorf("fake EDGE_TOKEN_MODE requires DEPLOYMENT_ENVIRONMENT=local")
		}
		return Config{
			ServiceName:     serviceName,
			Addr:            addr,
			OrdersURL:       ordersURL,
			OIDCIssuer:      oidcIssuer,
			OIDCClientID:    oidcClientID,
			TokenMode:       tokenMode,
			LocalClientAuth: localClientAuth == "fake",
			LogLevel:        service.ParseLogLevel(os.Getenv("LOG_LEVEL")),
		}, nil
	}

	exchangeClientID := strings.TrimSpace(os.Getenv("OIDC_EXCHANGE_CLIENT_ID"))
	if exchangeClientID == "" {
		return cfg, fmt.Errorf("OIDC_EXCHANGE_CLIENT_ID is required")
	}

	oidcClientSecret := os.Getenv("OIDC_CLIENT_SECRET")
	if oidcClientSecret == "" {
		return cfg, fmt.Errorf(
			"OIDC_CLIENT_SECRET is required",
		)
	}
	actorClientID := strings.TrimSpace(os.Getenv("OIDC_ACTOR_CLIENT_ID"))
	if actorClientID == "" {
		return cfg, fmt.Errorf("OIDC_ACTOR_CLIENT_ID is required")
	}
	actorClientSecret := os.Getenv("OIDC_ACTOR_CLIENT_SECRET")
	if actorClientSecret == "" {
		return cfg, fmt.Errorf("OIDC_ACTOR_CLIENT_SECRET is required")
	}

	oidcScopes := os.Getenv("OIDC_SCOPES")
	if len(strings.Fields(oidcScopes)) == 0 {
		return cfg, fmt.Errorf(
			"OIDC_SCOPES is required",
		)
	}
	slog.Debug("OIDC_SCOPES", "value", oidcScopes)

	oidcAudience := os.Getenv("OIDC_AUDIENCE")
	if oidcAudience == "" {
		return cfg, fmt.Errorf(
			"OIDC_AUDIENCE is required",
		)
	}
	slog.Debug("OIDC_AUDIENCE", "value", oidcAudience)

	awsRegion := os.Getenv("AWS_REGION")
	if awsRegion == "" {
		return cfg, fmt.Errorf(
			"AWS_REGION is required",
		)
	}
	slog.Debug("AWS_REGION", "value", awsRegion)

	logLevel := service.ParseLogLevel(os.Getenv("LOG_LEVEL"))
	slog.Debug("LOG_LEVEL", "value", logLevel)

	return Config{
		ServiceName:           serviceName,
		Addr:                  addr,
		OrdersURL:             ordersURL,
		OIDCIssuer:            oidcIssuer,
		OIDCClientID:          oidcClientID,
		OIDCExchangeClientID:  exchangeClientID,
		OIDCClientSecret:      oidcClientSecret,
		OIDCActorClientID:     actorClientID,
		OIDCActorClientSecret: actorClientSecret,
		OIDCScopes:            strings.Fields(oidcScopes),
		OIDCAudience:          oidcAudience,
		AWSRegion:             awsRegion,
		TokenMode:             tokenMode,
		LogLevel:              logLevel,
	}, nil
}
