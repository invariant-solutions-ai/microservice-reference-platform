// Copyright 2026 Invariant Solutions LLC
// SPDX-License-Identifier: Apache-2.0

package kafka

import (
	"testing"
	"time"

	"github.com/invariant-solutions-ai/microservice-reference-platform/services/orders/contracts/events"
)

func TestNewRecordMatchesDocumentedContract(t *testing.T) {
	record, err := newRecord(events.OrderCreated{
		EventID: "11111111-1111-4111-8111-111111111111", OrderID: "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa",
		EventType: events.OrderCreatedEventType, SchemaVersion: events.OrderCreatedSchemaVersion,
		OccurredAt: time.Date(2026, time.January, 2, 3, 4, 5, 0, time.UTC),
	})
	if err != nil {
		t.Fatal(err)
	}
	want := `{"eventId":"11111111-1111-4111-8111-111111111111","orderId":"aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa","eventType":"order.created","schemaVersion":1,"occurredAt":"2026-01-02T03:04:05Z"}`
	if string(record.Key) != "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa" || string(record.Value) != want {
		t.Fatalf("record = %s: %s", record.Key, record.Value)
	}
}
