// Copyright 2026 Invariant Solutions LLC
// SPDX-License-Identifier: Apache-2.0

// Package kafka publishes order events to Kafka.
package kafka

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/twmb/franz-go/pkg/kgo"

	"github.com/invariant-solutions-ai/microservice-reference-platform/services/orders/contracts/events"
)

type Producer struct {
	client *kgo.Client
}

func NewProducer(brokers []string) (*Producer, error) {
	client, err := kgo.NewClient(
		kgo.SeedBrokers(brokers...),
		kgo.DefaultProduceTopic(events.OrdersTopic),
		// Let the caller's deadline bound a batch. Consumers already deduplicate
		// by event ID, so an uncertain delivery can safely be retried.
		kgo.AllowIdempotentProduceCancellation(),
	)
	if err != nil {
		return nil, fmt.Errorf("create Kafka client: %w", err)
	}
	return &Producer{client: client}, nil
}

func (p *Producer) Close() {
	p.client.Close()
}

// Publish returns nil only if all in-sync replicas acknowledged every event.
func (p *Producer) Publish(ctx context.Context, batch []events.OrderCreated) error {
	records := make([]*kgo.Record, len(batch))
	for i, event := range batch {
		record, err := newRecord(event)
		if err != nil {
			return err
		}
		records[i] = record
	}
	if err := p.client.ProduceSync(ctx, records...).FirstErr(); err != nil {
		return fmt.Errorf("produce order events: %w", err)
	}
	return nil
}

func newRecord(event events.OrderCreated) (*kgo.Record, error) {
	value, err := json.Marshal(event)
	if err != nil {
		return nil, fmt.Errorf("encode event %s: %w", event.EventID, err)
	}
	return &kgo.Record{Key: []byte(event.OrderID), Value: value}, nil
}
