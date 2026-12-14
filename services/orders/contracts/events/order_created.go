// Copyright 2026 Invariant Solutions LLC
// SPDX-License-Identifier: Apache-2.0

package events

import "time"

// OrdersTopic is the Kafka topic for order events, keyed by order ID.
const OrdersTopic = "orders.events"

const OrderCreatedEventType = "order.created"

const OrderCreatedSchemaVersion = 1

type OrderCreated struct {
	EventID       string    `json:"eventId"`
	OrderID       string    `json:"orderId"`
	EventType     string    `json:"eventType"`
	SchemaVersion int       `json:"schemaVersion"`
	OccurredAt    time.Time `json:"occurredAt"`
	TraceID       string    `json:"traceId,omitempty"`
}
