// Copyright 2026 Invariant Solutions LLC
// SPDX-License-Identifier: Apache-2.0

package events

import "time"

const OrderCreatedEventType = "order.created"

const OrderCreatedSchemaVersion = 1

type OrderCreated struct {
	EventID       string              `json:"eventId"`
	OrderID       string              `json:"orderId"`
	EventType     string              `json:"eventType"`
	SchemaVersion int                 `json:"schemaVersion"`
	OccurredAt    time.Time           `json:"occurredAt"`
	Payload       OrderCreatedPayload `json:"payload"`
}

type OrderCreatedPayload struct {
	CustomerID string `json:"customerId"`
}
