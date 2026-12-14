# Order Events

Orders saves each new `pending` order and its creation event atomically in a
PostgreSQL outbox. A separate publisher process delivers the events to Kafka. The
wider order lifecycle described below remains **proposed**: there is no
transition API or event consumer yet.

## Order states

Order state describes the business lifecycle, not the outbox publisher's
delivery state.

| State | Proposed meaning |
| --- | --- |
| `pending` | The order and its outbox event have been committed. |
| `queued` | A consumer accepted the order for processing. |
| `processing` | A consumer received the event and is processing it. |
| `completed` | The consumer completed processing successfully. |
| `cancelled` | The customer cancelled the order. |
| `queuing_failed` | The order could not be accepted for processing. |
| `processing_failed` | Consumer processing attempts were exhausted and the event is dead-lettered. |
| `undetermined` | A non-idempotent action has an unknown outcome, such as after a timeout. Retry idempotent actions instead. |

The proposed normal path is `pending -> queued -> processing -> completed`.
Failure, cancellation, and uncertain outcomes are alternatives at the
appropriate stages. Cancellation races, recovery transitions, and how
processing results return to Orders need further design.

Creation sets `pending`. The repository and PostgreSQL `update_order_status`
procedure accept all listed states and reject unknown states and missing
orders, but do not enforce transition rules or create additional events. There
is no status-update API or automatic status update, and the outbox publisher does
not change order status.

## Event contract

The outbox stores a reference-only `order.created` event, published to the
`orders.events` topic and keyed by `orderId`. The event ID is generated once and
stays the same for every retry.

```json
{
  "eventId": "11111111-1111-4111-8111-111111111111",
  "orderId": "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa",
  "eventType": "order.created",
  "schemaVersion": 1,
  "occurredAt": "2026-01-02T03:04:05Z",
  "traceId": "11111111111111111111111111111111"
}
```

The event includes `traceId` when a valid active trace exists;
otherwise the outbox `trace_id` column is null. The trace ID can correlate logs,
but it does not include the span context needed for full distributed trace
propagation.
The event contains no customer details, items, or tokens.
Consumers needing order details must use an authorized Orders interface. The Go
contract is `services/orders/contracts/events`.

## Delivery

1. The `create_order_with_event` procedure inserts the `pending` order, its items,
   and one outbox event atomically. A failure of any insertion rolls back the
   call. A successful response means this transaction committed, not that Kafka
   accepted or a consumer processed the event.
2. The publisher polls every second for unpublished events, oldest first, in
   batches of up to 100. It locks the batch with `FOR UPDATE SKIP LOCKED`, so
   several publishers can run without claiming the same event.
3. It waits for all in-sync Kafka replicas to acknowledge the batch, then sets
   `published_at` and commits.
4. If publishing fails or takes longer than ten seconds, the batch stays
   unpublished and is retried indefinitely. The delay doubles from one second up
   to thirty.

Kafka availability does not affect order creation when PostgreSQL is healthy.

Delivery is **at least once**. If the publisher stops after Kafka acknowledges a
batch but before PostgreSQL commits, the batch is published again. Consumers must
deduplicate by `eventId`.

Monitor `orders.outbox.publish.failures` and the number of rows where
`published_at IS NULL`. Published rows are retained until manually deleted.

[ADR-0002](decisions/0002-publish-events-with-a-transactional-outbox.md) records
why the publisher holds a transaction instead of using leases and dead letters.

## Code

| Location | Responsibility |
| --- | --- |
| `services/orders/contracts/events/` | Event contract and topic name. |
| `services/orders/internal/persistence/postgres/outbox.go` | Claims events and marks them published. |
| `services/orders/internal/outbox/` | Polling, batching, and retry. |
| `services/orders/internal/messaging/kafka/` | Kafka producer. |
| `services/orders/cmd/outbox-publisher/` | Publisher process. |

Kafka authentication and TLS are not implemented; the local broker is plaintext.
The unique order ID permits only one outbox event per order, so adding further
order events will require revisiting that constraint.
