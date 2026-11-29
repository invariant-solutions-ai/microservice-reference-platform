# Architecture

## Purpose

`microservice-reference-platform` is an early-stage reference architecture for independently deployable Go microservices behind a thin edge service. It is not a production-ready application or deployment template.

The initial implementation deliberately starts small. The first vertical slice is:

`Client -> Edge Service -> Orders Service -> PostgreSQL`

The initial implementation includes HTTP routing, structured logging, W3C trace-context propagation through OpenTelemetry, PostgreSQL-backed Orders storage, and shared runtime infrastructure modules. Asynchronous messaging and Kubernetes deployment remain deferred.

## Architecture Principles

### Thin edge service

The edge service is the external entry point to the platform. Its responsibilities are limited to cross-cutting concerns that belong at the system boundary, including:

- authentication;
- request routing;
- rate limiting;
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

Interactions between independently deployable components use explicit contracts. HTTP is the first synchronous transport. An order-created event contract is declared, but event publication and consumption are not implemented.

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
- persist Orders data; and
- verify delegated tokens and enforce read/write scopes.

### PostgreSQL

PostgreSQL is provisioned for the Orders service through local Compose configuration, which applies schema migrations before starting Orders.

Only the Orders service accesses the Orders database directly.

## Initial Request Flow

1. A client sends an Orders request to the edge service.
2. The edge service authenticates the caller and exchanges its token for a delegated token.
3. The edge service forwards the request to the Orders service.
4. The Orders service verifies the token and checks the scope before executing application behavior.
5. The Orders service reads or writes PostgreSQL repository data as required.
6. The response returns through the edge service to the client.

Local fake token exchange is explicitly opt-in and is not suitable for deployed environments.

## Proposed Order Events

Orders atomically stores a creation event with each new order in a PostgreSQL
outbox. The [Orders outbox and lifecycle design](order-events.md) proposes
publishing those events to Kafka from a separate worker. The publisher and
future order-state transitions are not implemented.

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

## Planned Repository Shape

    microservice-reference-platform/
    ├── services/
    │   ├── edge/
    │   │   ├── cmd/
    │   │   ├── internal/
    │   │   └── go.mod
    │   └── orders/
    │       ├── cmd/
    │       ├── httpapi/
    │       ├── internal/
    │       ├── migrations/
    │       └── go.mod
    ├── shared/
    │   ├── observability/
    │   └── service/
    ├── deployments/
    │   └── compose/
    ├── docs/
    │   └── decisions/
    ├── tests/
    ├── go.work
    ├── Makefile
    └── README.md

Directories are added when their corresponding implementation milestone begins rather than creating empty scaffolding up front.

## Deferred Capabilities

The following capabilities are intentionally outside the initial vertical slice:

- asynchronous messaging;
- application event publishing and consumption;
- outbox event publication and retry;
- inventory processing;
- catalog service;
- Kubernetes manifests;
- production secret management;
- load and resilience testing.

The platform has distributed trace propagation and OTLP trace and metric export through OpenTelemetry. Local Compose includes a collector that logs received traces and metrics, but no telemetry backend. See the [metrics reference](../README.md#metrics) for instruments and bounded attributes.

They will be introduced through separate architecture decisions and commit-sized changes when the project reaches those milestones.

## Architecture Decisions

- [ADR-0001: Use Multiple Go Modules](decisions/0001-use-multiple-go-modules.md)
- [ADR-0003: Use Service-Owned Data](decisions/0003-use-service-owned-data.md)
- [ADR-0004: Use W3C Trace Context](decisions/0004-use-w3c-trace-context.md)
