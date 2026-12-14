# Changelog

All notable changes to this project will be documented in this file.

## [Unreleased]

### Added

- Bearer authentication at Edge with Cognito token exchange, and Terraform for the user pool.
- Delegated-token verification and read/write scope enforcement in Orders.
- Order ownership: callers can read only the orders they created.
- Transactional outbox and a publisher that delivers order events to Kafka.
- Local authentication that runs the whole platform without an identity provider.
- OpenTelemetry metrics for HTTP, PostgreSQL, token exchange, and event publication.
- Request deadlines, a 64 KiB body limit, and a limit of 100 items per order.

### Changed

- Docker Compose uses local authentication unless Cognito is configured.
- Retrieved orders match the created order, including item order and timestamp.
- Orders created before ownership was recorded can no longer be read through the API.
- Upstream timeouts return 504, and Edge proxy errors use `application/problem+json`.
- Edge metrics, logs, and spans record the matched route instead of `/api/`.

### Security

- Authentication failures are logged without tokens.
- Go is upgraded to 1.27.5, and vulnerable dependencies are updated.

## [0.1.0] - 2026-11-22

### Added

- Edge HTTP service for routing Orders API requests.
- Orders service with domain and application layers and PostgreSQL persistence.
- Shared structured logging and graceful HTTP server lifecycle.
- OpenTelemetry trace-context propagation and OTLP export.
- Docker Compose environment with PostgreSQL migrations and an OpenTelemetry Collector.
- API and architecture documentation, architecture decision records, and contribution guidance.
- Build, unit, race, integration, container, dependency, and vulnerability checks in CI.
- Production container images for the Edge and Orders services.

### Changed

- PostgreSQL readiness now reflects database availability.
- The initial public documentation now describes the working vertical slice and its release scope.
- PostgreSQL connections require verified TLS unless explicitly disabled for local development.
- JSON decoding rejects trailing data and Orders quantities outside the supported range.
- Go is upgraded to 1.27.3.

### Security

- PostgreSQL TLS verification is required by default.
- Container and CI checks cover service behavior and known Go vulnerabilities.
