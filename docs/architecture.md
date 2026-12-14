# Architecture

## Purpose

`microservice-reference-platform` is an early-stage reference architecture for independently deployable Go microservices behind a thin edge service. It is not a production-ready application or deployment template.

The initial implementation deliberately starts small. The first vertical slice is:

`Client -> Edge Service -> Orders Service -> PostgreSQL -> Outbox Publisher -> Kafka`

The initial implementation includes HTTP routing, structured logging, W3C trace-context propagation through OpenTelemetry, PostgreSQL-backed Orders storage, transactional publication of order events, and shared runtime infrastructure modules. Event consumers and Kubernetes deployment remain deferred.

## Architecture Principles

### Thin edge service

The edge service is the external entry point to the platform. Its responsibilities are limited to cross-cutting concerns that belong at the system boundary, including:

- authentication;
- request routing;
- request size and time limits;
- request correlation; and
- edge-level telemetry.

The edge service must not contain business rules owned by downstream services.

### Independently deployable services

Each service is a separate Go module and deployable unit. A service owns its application behavior and may be built, tested, deployed, and scaled without importing another service's implementation.

Services communicate through explicit network or messaging contracts rather than direct Go module dependencies on other services.

### Service-owned data

A service owns the persistent data required by its domain. Other services do not access that database directly.

The Orders service owns its PostgreSQL schema, migrations, and persistence implementation.

### Explicit contracts

Interactions between independently deployable components use explicit contracts. HTTP is the first synchronous transport. Order-created events are published to Kafka under a versioned contract; nothing consumes them yet.

### Delay shared abstractions

Code is not moved into shared modules merely because two implementations look similar. Shared modules are introduced only after a stable cross-service infrastructure capability or integration contract emerges.

This avoids premature coupling between services.

## Initial Components

### Edge Service

Responsibilities:

- receive external HTTP requests;
- authenticate callers and exchange delegated tokens;
- establish request correlation;
- apply edge-level policies;
- route requests to the appropriate service; and
- expose health and readiness information.

The edge service does not own Orders business logic or Orders persistence.

### Orders Service

Responsibilities:

- implement the Orders domain;
- validate Orders business rules;
- expose the Orders HTTP API;
- persist Orders data;
- verify delegated tokens, enforce read/write scopes, and restrict orders to the subject that created them; and
- publish order events through a separate outbox publisher process.

### PostgreSQL

PostgreSQL is provisioned for the Orders service through local Compose configuration, which applies schema migrations before starting Orders.

Only the Orders service accesses the Orders database directly.

## Initial Request Flow

1. A client sends an Orders request to the edge service.
2. The edge service authenticates the caller and exchanges its token for a delegated token.
3. The edge service forwards the request to the Orders service.
4. The Orders service verifies the token and checks the scope before executing application behavior, and returns an order only to the subject that created it.
5. The Orders service reads or writes PostgreSQL repository data as required.
6. The response returns through the edge service to the client.

Local fake token exchange is explicitly opt-in and is not suitable for deployed environments.

## Order Events

Orders atomically stores a creation event with each new order in a PostgreSQL
outbox. The outbox publisher, a separate process built from the Orders module,
delivers those events to Kafka at least once. See [order events](order-events.md)
and [ADR-0002](decisions/0002-publish-events-with-a-transactional-outbox.md).
Order-state transitions and event consumers are not implemented.

## Dependency Rules

Allowed dependency direction:

- service application code may depend on code within the same service module;
- infrastructure implementations may implement interfaces defined by the owning service;
- services may depend on narrowly scoped shared infrastructure modules after those modules are intentionally introduced; and
- services may exchange explicit HTTP or event contracts.

Disallowed dependency direction:

- Production Edge code must not import the Orders implementation module.
- Orders must not import the Edge implementation module.
- One domain service must not import another domain service's implementation.
- One service must not directly query another service's database.
- Runtime service communication is over HTTP. Edge test code may import the Orders HTTP API to assemble both handlers in-process.

The Edge module's test-only dependency on the Orders HTTP API is why the Edge Docker build context includes the Orders module: its `go.mod` uses a local replacement for that module.

## Repository Shape

    microservice-reference-platform/
    ├── services/
    │   ├── edge/
    │   │   ├── cmd/                  (service, local-token)
    │   │   └── internal/
    │   └── orders/
    │       ├── cmd/                  (service, outbox-publisher)
    │       ├── contracts/
    │       ├── httpapi/              (in-process API for Edge tests)
    │       ├── internal/
    │       └── migrations/
    ├── shared/
    │   ├── auth/
    │   ├── observability/
    │   └── service/
    ├── deployments/
    │   ├── aws/
    │   └── compose/
    ├── docs/
    │   └── decisions/
    ├── scripts/
    ├── go.work
    └── Makefile

Each service and shared directory is a Go module.

## Deferred Capabilities

The following capabilities are intentionally outside the initial vertical slice:

- event consumers and order-state transitions;
- idempotent order creation;
- rate limiting;
- inventory processing;
- catalog service;
- Kubernetes manifests;
- production secret management;
- load and resilience testing.

The platform has distributed trace propagation and OTLP trace and metric export through OpenTelemetry. Local Compose includes a collector that logs received traces and metrics, but no telemetry backend. See the [metrics reference](../README.md#metrics) for instruments and bounded attributes.

Deferred capabilities will be introduced through separate architecture decisions and commit-sized changes when the project reaches those milestones.

## Architecture Decisions

- [ADR-0001: Use Multiple Go Modules](decisions/0001-use-multiple-go-modules.md)
- [ADR-0002: Publish Events with a Transactional Outbox](decisions/0002-publish-events-with-a-transactional-outbox.md)
- [ADR-0003: Use Service-Owned Data](decisions/0003-use-service-owned-data.md)
- [ADR-0004: Use W3C Trace Context](decisions/0004-use-w3c-trace-context.md)
