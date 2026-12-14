# ADR-0002: Publish Events with a Transactional Outbox

## Status

Accepted

## Context

Other services need to learn that an order was created. Writing to PostgreSQL and
Kafka in one request cannot be atomic: a failure between the two either loses the
event or announces an order that does not exist. Order creation should also keep
working while Kafka is unavailable.

## Decision

Orders writes each event to an outbox table in the same transaction as the order.
A separate publisher process polls the table, produces to Kafka, and marks rows
published.

The publisher selects a batch with `FOR UPDATE SKIP LOCKED` and holds the
transaction open while it waits, for at most ten seconds, for Kafka to
acknowledge the batch. A failed batch is rolled back and retried indefinitely
with exponential backoff.

## Alternatives

- **Claim rows with expiring leases.** This avoids holding a transaction during a
  network call, but needs lease columns, fencing, and recovery of expired claims.
  It becomes worthwhile if batches are slow or many publishers run.
- **Give up after a fixed number of attempts and dead-letter the event.** Events
  are built from constrained columns, so failures come from the broker rather
  than from one bad event. Giving up would turn an outage into manual recovery.
- **Change data capture.** This removes polling but adds a connector platform to
  operate.

## Consequences

- Delivery is at least once. A crash after Kafka acknowledges a batch but before
  the transaction commits publishes it again, so consumers must deduplicate by
  `eventId`.
- Several publishers can run at once. Events for different orders may then be
  published out of order.
- Each publisher holds one database connection and its row locks while producing.
- Polling adds up to about one second of latency.
- Published rows accumulate until a retention job is added.
