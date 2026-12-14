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
	defaultOrdersPort  = ":8081"
	defaultServiceName = "orders"
)

type Config struct {
	ServiceName          string
	Addr                 string
	LogLevel             slog.Level
	DatabaseURL          string
	OIDCIssuer           string
	OIDCExchangeClientID string
	OIDCAudience         string
	TokenMode            string
	FakeJWKSURL          string
}

func Load() (Config, error) {
	serviceName := os.Getenv("ORDERS_SERVICE_NAME")
	if serviceName == "" {
		serviceName = defaultServiceName
	}
	addr := os.Getenv("ORDERS_ADDR")
	if addr == "" {
		addr = defaultOrdersPort
	}
	slog.Debug("ORDERS_ADDR", "value", addr)

	logLevel := service.ParseLogLevel(os.Getenv("LOG_LEVEL"))
	slog.Debug("LOG_LEVEL", "value", logLevel)

	mode := strings.TrimSpace(os.Getenv("ORDERS_TOKEN_MODE"))
	if mode == "" {
		mode = "cognito"
	}
	oidcIssuer := os.Getenv("OIDC_ISSUER")
	exchangeClientID := strings.TrimSpace(os.Getenv("OIDC_EXCHANGE_CLIENT_ID"))
	oidcAudience := strings.TrimSpace(os.Getenv("OIDC_AUDIENCE"))
	fakeJWKSURL := ""
	switch mode {
	case "cognito":
		if oidcIssuer == "" {
			return Config{}, fmt.Errorf("OIDC_ISSUER is required")
		}
		if exchangeClientID == "" {
			return Config{}, fmt.Errorf("OIDC_EXCHANGE_CLIENT_ID is required")
		}
		if oidcAudience == "" {
			return Config{}, fmt.Errorf("OIDC_AUDIENCE is required")
		}
	case "fake":
		if os.Getenv("DEPLOYMENT_ENVIRONMENT") != "local" {
			return Config{}, fmt.Errorf("fake ORDERS_TOKEN_MODE requires DEPLOYMENT_ENVIRONMENT=local")
		}
		fakeJWKSURL = envOrDefault("ORDERS_FAKE_JWKS_URL", "http://localhost:8080/.well-known/jwks.json")
		parsed, err := url.Parse(fakeJWKSURL)
		if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" ||
			parsed.User != nil || parsed.RawQuery != "" || parsed.Fragment != "" {
			return Config{}, fmt.Errorf("ORDERS_FAKE_JWKS_URL must be an absolute HTTP(S) URL without credentials, query or fragment")
		}
	default:
		return Config{}, fmt.Errorf("ORDERS_TOKEN_MODE must be cognito or fake")
	}

	return Config{
		ServiceName:          serviceName,
		Addr:                 addr,
		LogLevel:             logLevel,
		DatabaseURL:          databaseURL(),
		OIDCIssuer:           oidcIssuer,
		OIDCExchangeClientID: exchangeClientID,
		OIDCAudience:         oidcAudience,
		TokenMode:            mode,
		FakeJWKSURL:          fakeJWKSURL,
	}, nil
}

// PublisherConfig configures the outbox publisher.
type PublisherConfig struct {
	LogLevel     slog.Level
	DatabaseURL  string
	KafkaBrokers []string
}

func LoadPublisher() (PublisherConfig, error) {
	brokers := strings.FieldsFunc(os.Getenv("KAFKA_BROKERS"), func(r rune) bool { return r == ',' || r == ' ' })
	if len(brokers) == 0 {
		return PublisherConfig{}, fmt.Errorf("KAFKA_BROKERS is required")
	}
	return PublisherConfig{
		LogLevel:     service.ParseLogLevel(os.Getenv("LOG_LEVEL")),
		DatabaseURL:  databaseURL(),
		KafkaBrokers: brokers,
	}, nil
}

func databaseURL() string {
	host := envOrDefault("POSTGRES_HOST", "localhost")
	port := envOrDefault("POSTGRES_PORT", "5432")
	database := envOrDefault("POSTGRES_DATABASE", "orders")
	user := envOrDefault("POSTGRES_USER", "orders")
	params := url.Values{"sslmode": {envOrDefault("PGSSLMODE", "verify-full")}}
	databaseURL := url.URL{
		Scheme:   "postgres",
		User:     url.UserPassword(user, os.Getenv("POSTGRES_PASSWORD")),
		Host:     net.JoinHostPort(host, port),
		Path:     "/" + database,
		RawPath:  "/" + url.PathEscape(database),
		RawQuery: params.Encode(),
	}
	return databaseURL.String()
}

func envOrDefault(name, fallback string) string {
	if value := os.Getenv(name); value != "" {
		return value
	}
	return fallback
}
