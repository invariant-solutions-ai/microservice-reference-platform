# microservice-reference-platform

A reference implementation for building independently deployable Go microservices
behind a thin HTTP edge service.

> **Release scope:** The initial public release demonstrates an early working
> vertical slice; this is not a production-ready application or deployment
> template. Review the [architecture](docs/architecture.md) and [security
> policy](SECURITY.md) before adapting it.

## What is included

- An HTTP edge service that routes Orders requests.
- An Orders service with domain and application layers and PostgreSQL persistence.
- Shared structured logging, graceful HTTP server lifecycle, and OpenTelemetry
  trace-context propagation and OTLP trace and metric export.
- A local Docker Compose environment with PostgreSQL migrations, Kafka, and an
  OpenTelemetry Collector.
- Go unit and integration tests and CI checks for build quality, dependencies,
  known Go vulnerabilities, and container behavior.

Edge authentication uses Cognito; Orders verifies delegated tokens and enforces
read/write scopes. Asynchronous messaging, Kubernetes deployment, and production
secret management are not implemented. Do not expose the sample services to
untrusted networks or use the Compose credentials in a deployed environment. See [Deferred
Capabilities](docs/architecture.md#deferred-capabilities) for the current
scope.

Orders stores creation events atomically in a PostgreSQL outbox. Kafka
publication and order-state transitions remain unimplemented; see the
[outbox and lifecycle design](docs/order-events.md).

## Run locally

You need Docker Engine with Docker Compose v2 and a configured Cognito user
pool. Copy `.env.example` to `.env` and set the Cognito values before starting.
`OIDC_CLIENT_ID` identifies the incoming token's app client;
`OIDC_EXCHANGE_CLIENT_ID` and `OIDC_CLIENT_SECRET` identify the app client
enabled for token-exchange delegation. `OIDC_ACTOR_CLIENT_ID` and
`OIDC_ACTOR_CLIENT_SECRET` identify a separate machine-to-machine app client
with `ALLOW_CLIENT_TOKEN_AUTH`. Set `OIDC_SCOPES` to the space-separated
downstream scopes, `OIDC_AUDIENCE` to `orders`, and `AWS_REGION` to the user
pool's region. The exchange is limited to the subject's granted scopes; Orders
requires `orders/read` for reads and `orders/write` for writes. Never commit real
secrets.

To fake downstream token acquisition locally, set `DEPLOYMENT_ENVIRONMENT=local`
and `EDGE_TOKEN_MODE=fake` in `.env`. The fake exchanger derives a new JWT
from the incoming subject and scopes, with an `orders` audience and the same
expiration. Edge publishes the public key at `/.well-known/jwks.json`; Orders
uses it to verify the locally signed token before checking its scopes. The
private key changes on Edge restart. This local HTTP key exchange is not
suitable for deployed environments. Edge still requires a valid Cognito access
token and reachable Cognito JWKS for incoming requests.

The default `EDGE_TOKEN_MODE=cognito` retains the real exchange. Compose selects
the corresponding Orders mode automatically. When running binaries manually
outside Compose with fake exchange and Cognito client authentication, also set
`ORDERS_TOKEN_MODE=fake`; Orders fetches Edge's keys from
`http://localhost:8080/.well-known/jwks.json` by default. Override this with
`ORDERS_FAKE_JWKS_URL` if needed. Fake mode does not require exchange or actor
credentials, scopes, audience, or AWS region.

From the repository root, build and start the platform:

```sh
docker compose --env-file .env -f deployments/compose/compose.yaml up -d --build
```

The edge service is available at `http://localhost:8080`; the Orders service is
also exposed directly at `http://localhost:8081` for local development. Compose
binds these ports to loopback. It starts PostgreSQL, applies the Orders schema
migration, and starts Kafka and the OpenTelemetry Collector. Kafka is available
at `localhost:9092` on the host and `kafka:9092` to Compose services. It is a
single-node, plaintext broker for local development; the services do not yet
publish or consume events. The collector logs received traces and metrics; no
telemetry backend is included.

Check service health and readiness:

```sh
curl -i http://localhost:8080/health
curl -i http://localhost:8081/ready
```

Create and retrieve an order through the edge API:

```sh
curl -i -X POST http://localhost:8080/api/v1/orders \
  -H "Authorization: Bearer REPLACE_WITH_COGNITO_ACCESS_TOKEN" \
  -H "Content-Type: application/json" \
  -d '{
    "customerId": "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb",
    "items": [
      {
        "productId": "cccccccc-cccc-4ccc-8ccc-cccccccccccc",
        "quantity": 2
      }
    ]
  }'
```

The response includes the generated `orderId`; use it to retrieve the order:

```sh
curl -i -H "Authorization: Bearer REPLACE_WITH_COGNITO_ACCESS_TOKEN" \
  http://localhost:8080/api/v1/orders/REPLACE_WITH_ORDER_ID
```

See the [Orders API reference](docs/api.md) for routes, request validation, and
error responses.

PostgreSQL and Kafka data persist in the `postgres-data` and `kafka-data`
volumes across restarts. Stop the platform with:

```sh
docker compose --env-file .env -f deployments/compose/compose.yaml down
```

This keeps both data volumes. Add `--volumes` only when you intend to delete
the local database and Kafka data. To change the host ports, set `EDGE_PORT`,
`ORDERS_PORT`, `POSTGRES_PORT`, `KAFKA_PORT`, or `OTEL_PORT` before running
Compose.

## Run services outside Docker

Go `1.27.5` is required. If you do not already have a local `.env`, copy
`.env.example` to `.env` in the repository root. The service binaries load this
file when started from the root. Start the database, migration job, and collector:

```sh
docker compose --env-file .env -f deployments/compose/compose.yaml up -d postgres migrate otel-collector
```

In separate terminals, run:

```sh
make run-edge
make run-orders
```

These Make targets use local fake client authentication and delegation, without
Cognito. They bind Edge and Orders to `127.0.0.1:8080` and `127.0.0.1:8081`.
After Edge starts, obtain a one-hour local token and test a read in PowerShell:

```powershell
$token = make local-token
curl.exe -i -H "Authorization: Bearer $token" http://localhost:8080/api/v1/orders/aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa
```

The token has both Orders scopes; a `404` confirms authorization succeeded if
the example order does not exist. To request fewer scopes, use
`go run ./services/edge/cmd/local-token -scope "orders/read"`. Edge creates a
local client signing key in the current user's cache directory; anyone who can
read it can mint local tokens. Never use these local modes in deployed systems.
The `make` targets force local mode; run the service binaries without `-local`
to use Cognito configuration instead.

The Orders service defaults to PostgreSQL TLS verification
(`PGSSLMODE=verify-full`). The example `.env` sets `PGSSLMODE=disable` only for
the local Compose database. Keep TLS verification enabled for remote databases.
The sample database password is for local development only.

## Metrics

Both services export OTLP HTTP metrics, using the same standard endpoint
configuration as traces. The default export interval is 60 seconds; set
`OTEL_METRIC_EXPORT_INTERVAL` in milliseconds to change it (in the environment
or `.env` for Compose). With Compose,
inspect metrics with `docker compose --env-file .env -f deployments/compose/compose.yaml logs otel-collector`.

| Metric | Meaning |
| --- | --- |
| `http.server.request.count` | HTTP requests by method, route, status, and result |
| `http.server.request.duration` | HTTP request duration in seconds, with the same attributes |
| `edge.upstream.failures` | Upstream transport errors and HTTP 5xx responses |
| `cognito.token_exchange.failures` | Failed real Cognito exchange attempts, including actor-token and validation failures |
| `orders.postgresql.operation.duration` | Duration in seconds of each Orders `get`, `save`, or readiness `ping` |
| `orders.postgresql.operation.failures` | Failed repository operations, including conflicts and cancellations |

Repository results distinguish `success`, `not_found`, `conflict`, and `error`;
not-found reads are not counted as failures. HTTP routes are registered
templates, not raw paths, and unknown methods are grouped as `_OTHER`. Metrics
do not use order IDs, customer IDs, tokens, error messages, or trace IDs as
attributes. Fake local exchanges do not increment the Cognito failure counter.

## Development and CI

Install Go `1.27.5`, Git, GNU Make, PowerShell (`pwsh`), and Docker Compose v2
for the full local checks. Run:

```sh
make pre-commit
```

This runs formatting and license checks, module tidying, vet, builds, and unit
tests. The module-tidying step can update `go.mod` or `go.sum`; review any such
changes. PostgreSQL integration tests require `ORDERS_TEST_DATABASE_URL` and a
database user that can create and drop schemas.

GitHub Actions also runs race tests, PostgreSQL integration tests, container
smoke tests (including persistence across an Orders restart), dependency
review on pull requests, and `govulncheck` across all Go modules.

See [Contributing](CONTRIBUTING.md) for contributor guidelines and local hook
setup.

## Repository structure

- `services/edge` - external HTTP edge, routing, health/readiness, and tracing
- `services/orders` - Orders API, domain/application code, PostgreSQL repository,
  and migrations
- `shared/service` - shared logging and HTTP server lifecycle
- `shared/observability` - OpenTelemetry setup and OTLP export
- `deployments/compose` - local services and telemetry collector
- `docs` - architecture, API reference, and architecture decision records
- `go.work` - local Go workspace

## License

Licensed under the Apache License, Version 2.0. See [LICENSE](LICENSE).

Release history is documented in [CHANGELOG.md](CHANGELOG.md).
