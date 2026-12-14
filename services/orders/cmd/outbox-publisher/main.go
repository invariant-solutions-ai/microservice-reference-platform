// Copyright 2026 Invariant Solutions LLC
// SPDX-License-Identifier: Apache-2.0

// Command outbox-publisher publishes committed order events to Kafka.
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/invariant-solutions-ai/microservice-reference-platform/services/orders/internal/config"
	"github.com/invariant-solutions-ai/microservice-reference-platform/services/orders/internal/messaging/kafka"
	"github.com/invariant-solutions-ai/microservice-reference-platform/services/orders/internal/outbox"
	"github.com/invariant-solutions-ai/microservice-reference-platform/services/orders/internal/persistence/postgres"
	"github.com/invariant-solutions-ai/microservice-reference-platform/shared/service"
)

const serviceName = "orders-outbox-publisher"

func main() {
	if err := run(); err != nil {
		slog.Error("failed to run the outbox publisher", "error", err)
		os.Exit(1)
	}
}

func run() error {
	dotenvErr := service.LoadDotEnv()
	level := service.NewLogger(serviceName)
	if dotenvErr != nil {
		slog.Warn(".env file not loaded")
	}
	cfg, err := config.LoadPublisher()
	if err != nil {
		return fmt.Errorf("load config: %w", err)
	}
	level.Set(cfg.LogLevel)

	pool, err := pgxpool.New(context.Background(), cfg.DatabaseURL)
	if err != nil {
		return errors.New("failed to configure PostgreSQL pool")
	}
	defer pool.Close()

	producer, err := kafka.NewProducer(cfg.KafkaBrokers)
	if err != nil {
		return err
	}
	defer producer.Close()

	return service.RunWorker(serviceName, outbox.NewPublisher(postgres.NewOutbox(pool), producer).Run)
}
