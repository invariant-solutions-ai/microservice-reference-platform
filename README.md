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
- A transactional outbox and a publisher that delivers order events to Kafka.
- A local Docker Compose environment with PostgreSQL migrations, Kafka, and an
  OpenTelemetry Collector.
- Go unit and integration tests and CI checks for build quality, dependencies,
  known Go vulnerabilities, and container behavior.

Edge authenticates callers and exchanges their token for one scoped to Orders.
Orders verifies that token, enforces read/write scopes, and lets callers read
only the orders they created. Tokens come from Cognito or, for local use, from
built-in fakes that need no identity provider.

Event consumers, order-state transitions, Kubernetes deployment, and production
secret management are not implemented. Do not expose the sample services to
untrusted networks or use the Compose credentials in a deployed environment. See
[Deferred Capabilities](docs/architecture.md#deferred-capabilities) for the
current scope and [Order events](docs/order-events.md) for the outbox design.

## Run locally

You need only Docker Engine with Docker Compose v2. From the repository root,
build and start the platform:

```sh
docker compose -f deployments/compose/compose.yaml up -d --build
```

The edge service is available at `http://localhost:8080`; the Orders service is
also exposed directly at `http://localhost:8081` for local development. Compose
binds these ports to loopback. It also starts PostgreSQL, applies the Orders schema
migrations, and starts Kafka, the outbox publisher, and the OpenTelemetry
Collector. Kafka is available at `localhost:9092` on the host and `kafka:9092`
to Compose services. It is a single-node, plaintext broker for local
development. The collector logs received traces and metrics; no
telemetry backend is included.

Check service health and readiness:

```sh
curl -i http://localhost:8080/health
curl -i http://localhost:8081/ready
```

Mint a one-hour local token, then create an order through the edge API:

```sh
TOKEN=$(docker compose -f deployments/compose/compose.yaml exec -T edge /local-token -subject user-a)

curl -i -X POST http://localhost:8080/api/v1/orders \
  -H "Authorization: Bearer $TOKEN" \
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
curl -i -H "Authorization: Bearer $TOKEN" \
  http://localhost:8080/api/v1/orders/REPLACE_WITH_ORDER_ID
```

A token minted with `-subject user-b` receives `404 Not Found` for the same
order. Use `-scope "orders/read"` to request fewer scopes. In Git Bash on Windows,
set `MSYS_NO_PATHCONV=1` first so that container paths are not rewritten.

See the published event:

```sh
docker compose -f deployments/compose/compose.yaml exec kafka \
  /opt/kafka/bin/kafka-console-consumer.sh --bootstrap-server kafka:9092 \
  --topic orders.events --from-beginning --timeout-ms 5000
```

See the [Orders API reference](docs/api.md) for routes, request validation, and
error responses.

PostgreSQL and Kafka data persist in the `postgres-data` and `kafka-data`
volumes across restarts. Stop the platform with:

```sh
docker compose -f deployments/compose/compose.yaml down
```

This keeps both data volumes. Add `--volumes` only when you intend to delete
the local database and Kafka data. To change the host ports, set `EDGE_PORT`,
`ORDERS_PORT`, `POSTGRES_PORT`, `KAFKA_PORT`, or `OTEL_PORT` before running
Compose.

Local tokens are signed with a key that Edge generates inside its container, and
are accepted only when `DEPLOYMENT_ENVIRONMENT=local`. The default Edge image
does not contain the `/local-token` tool. Never use these modes in deployed
systems.

## Use Cognito

[`deployments/aws`](deployments/aws/README.md) provisions a Cognito user pool with
Terraform and can write its settings to `.env`. Token exchange may first need to
be enabled for your AWS account. To configure an existing pool instead, copy
`.env.example` to `.env` and set:

| Setting | Value |
| --- | --- |
| `EDGE_TOKEN_MODE`, `ORDERS_TOKEN_MODE` | `cognito` |
| `EDGE_LOCAL_CLIENT_AUTH` | empty |
| `OIDC_ISSUER`, `AWS_REGION` | the user pool's issuer URL and region |
| `OIDC_CLIENT_ID` | the app client that issues incoming access tokens |
| `OIDC_EXCHANGE_CLIENT_ID`, `OIDC_CLIENT_SECRET` | the app client enabled for token-exchange delegation |
| `OIDC_ACTOR_CLIENT_ID`, `OIDC_ACTOR_CLIENT_SECRET` | a separate machine-to-machine client with `ALLOW_CLIENT_TOKEN_AUTH` |
| `OIDC_SCOPES`, `OIDC_AUDIENCE` | `orders/read orders/write` and `orders` |

Then add `--env-file .env` to the `docker compose` commands above and send Cognito
access tokens instead of local ones. The exchange is limited to the scopes
granted to the caller. Never commit real secrets.

To accept real Cognito tokens but fake the exchange, keep `EDGE_TOKEN_MODE=fake`
and leave `EDGE_LOCAL_CLIENT_AUTH` empty; only `OIDC_ISSUER` and `OIDC_CLIENT_ID`
are then required.

## Run services outside Docker

Go `1.27.5` is required. If you do not already have a local `.env`, copy
`.env.example` to `.env` in the repository root. The service binaries load this
file when started from the root. Start PostgreSQL, Kafka, and the collector:

```sh
docker compose --env-file .env -f deployments/compose/compose.yaml up -d migrate kafka-topics otel-collector
```

In separate terminals, run:

```sh
make run-edge
make run-orders
make run-publisher
```

The Edge and Orders targets use local fake client authentication and delegation, without
Cognito. They bind Edge and Orders to `127.0.0.1:8080` and `127.0.0.1:8081`.
After Edge starts, obtain a one-hour local token and test a read:

```sh
TOKEN=$(make local-token)
curl -i -H "Authorization: Bearer $TOKEN" http://localhost:8080/api/v1/orders/aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa
```

In PowerShell, use `$token = make local-token` and `curl.exe` with `$token`.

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

The services and the outbox publisher export OTLP HTTP metrics, using the same standard endpoint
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
| `orders.outbox.published` | Order events published to Kafka |
| `orders.outbox.publish.failures` | Failed publish batches, which are retried |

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
smoke tests (authentication, order ownership, persistence, and event delivery
across restarts), dependency
review on pull requests, and `govulncheck` across all Go modules.

See [Contributing](CONTRIBUTING.md) for contributor guidelines and local hook
setup.

## Repository structure

- `services/edge` - external HTTP edge, routing, health/readiness, and tracing
- `services/orders` - Orders API, domain/application code, PostgreSQL repository,
  migrations, and outbox publisher
- `shared/auth` - token verification, Cognito token exchange, and local fakes
- `shared/service` - shared logging and HTTP server lifecycle
- `shared/observability` - OpenTelemetry setup and OTLP export
- `deployments/compose` - local services and telemetry collector
- `deployments/aws` - Terraform for the Cognito user pool
- `docs` - architecture, API reference, and architecture decision records
- `go.work` - local Go workspace

## License

Licensed under the Apache License, Version 2.0. See [LICENSE](LICENSE).

Release history is documented in [CHANGELOG.md](CHANGELOG.md).
