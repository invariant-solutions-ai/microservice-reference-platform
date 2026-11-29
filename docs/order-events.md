# Orders Outbox and Proposed Lifecycle

Orders saves each new `pending` order and its creation event atomically in a
PostgreSQL outbox. Kafka publication and the lifecycle described below remain
**proposed**: there is no publisher, transition API, or event consumer yet.

## Order states

Order state describes the business lifecycle, not the outbox publisher's
delivery state.

| State | Proposed meaning |
| --- | --- |
| `pending` | The order and its outbox event have been committed. |
| `queued` | Kafka acknowledged the order-created event. |
| `processing` | A consumer received the event and is processing it. |
| `completed` | The consumer completed processing successfully. |
| `cancelled` | The customer cancelled the order. |
| `queuing_failed` | Publication attempts were exhausted and the event is in dead-letter storage. |
| `processing_failed` | Consumer processing attempts were exhausted and the event is dead-lettered. |
| `undetermined` | A non-idempotent action has an unknown outcome, such as after a timeout. Retry idempotent actions instead. |

The proposed normal path is `pending -> queued -> processing -> completed`.
Failure, cancellation, and uncertain outcomes are alternatives at the
appropriate stages. Cancellation races, recovery transitions, and how
processing results return to Orders need further design.

Creation sets `pending`. The repository and PostgreSQL `update_order_status`
procedure accept all listed states and reject unknown states and missing
orders, but do not enforce transition rules or create additional events. There
is no status-update API or automatic status update. The proposed outbox
publisher would not update order status after publication.

## Event contract

The outbox stores a reference-only `order.created` event. Future publication is
planned for `orders.events`, keyed by `orderId`. The event ID is generated once
and must remain the same for every retry or manual replay.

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

The planned event includes `traceId` when a valid active trace exists;
otherwise the outbox `trace_id` column is null. The trace ID can correlate logs,
but it does not include the span context needed for full distributed trace
propagation.
The event contains no customer details, items, or tokens.
Consumers needing order details must use an authorized Orders interface. The
repository declares an `order.created` v1 Go contract, but it is not currently
published. External users of earlier versions of that Go contract should note
that its customer ID payload has been removed.

## Proposed delivery

1. The implemented `create_order_with_event` procedure inserts the `pending`
   order, items, and one outbox event atomically. Event ID and order ID are
   each unique in the outbox; a failure of any insertion rolls back the call.
   A successful response means this transaction committed, not that Kafka
   accepted or a consumer processed the event. The outbox stores the event
   fields as columns; the future publisher must construct the versioned JSON
   event from them.
2. Run an independently deployed Orders publisher that claims outbox records
   using short transactions and fenced, expiring leases. It publishes to Kafka
   without holding database locks and records the result.
3. Use three configurable attempts by default, including the first attempt.
   The default exponential backoff waits one second before the second attempt
   and two seconds before the third. Attempts and retry times survive restarts.
4. After the limit, retain the event in a PostgreSQL dead-letter state for
   manual inspection and recovery. This is not a Kafka dead-letter topic.

Kafka availability would not block order creation when PostgreSQL is healthy.
A Kafka acknowledgement means the broker accepted an event, not that a
consumer processed it. A timeout or crash can leave publication uncertain;
retrying or replaying can produce duplicates. Consumers must deduplicate by
`eventId`, including across publisher restarts.

With finite retries, an event can remain in PostgreSQL dead-letter storage
without reaching Kafka; delivery requires manual recovery. A dead-lettered
event may already have reached Kafka if its acknowledgement was lost.
Published and dead-letter records are retained until manually cleaned up.
Future operational procedures must guard against modifying actively leased
records, preserve the event ID on replay, and delete only intentionally selected
published or resolved dead-letter records.

## Proposed structure

The intended changes are within the Orders module and existing deployment:

| Location | Proposed responsibility |
| --- | --- |
| `services/orders/contracts/events/order_created.go` | Reference-only event contract. |
| `services/orders/internal/domain/order/` | Order states and validation; transition rules remain proposed. |
| `services/orders/internal/persistence/postgres/` and `migrations/` | Implemented atomic order/outbox persistence; fenced claims are proposed. |
| `services/orders/internal/outbox/` | Publisher orchestration and retry policy. |
| `services/orders/internal/messaging/kafka/` | Kafka producer adapter. |
| `services/orders/cmd/outbox-publisher/` | Separate publisher process. |
| `deployments/compose/compose.yaml` | Local publisher service alongside PostgreSQL and Kafka. |

The publisher and its new directories do not yet exist. Production Kafka
authentication and TLS are outside the local plaintext broker configuration.
The unique order ID currently permits only one outbox event per order; future
order events will require revisiting that constraint.
