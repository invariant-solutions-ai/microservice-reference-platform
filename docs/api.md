# Orders API

The edge service exposes the Orders API under `/api/v1` at
`http://localhost:8080`. It strips that prefix when forwarding to Orders. The
Orders service is also available directly at `http://localhost:8081` with the
same routes minus `/api/v1`.

The edge Orders endpoints require an access token, from Cognito or the local
token tool, in the `Authorization:
Bearer <token>` header. The edge exchanges it for a delegated token before
forwarding. Orders validates the delegated token's signature, issuer, client
ID, audience, and expiry before enforcing scopes on both direct and forwarded
requests. Missing or invalid tokens return `401 Unauthorized`; valid tokens
without the required scope return `403 Forbidden`.

An order belongs to the token subject that created it. `customerId` is
caller-supplied data and does not grant access.

## Create an order

`POST /api/v1/orders` (edge) or `POST /orders` (Orders service)

Requires the `orders/write` scope.

Request body:

```json
{
  "customerId": "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb",
  "items": [
    {
      "productId": "cccccccc-cccc-4ccc-8ccc-cccccccccccc",
      "quantity": 2
    }
  ]
}
```

`customerId` and each `productId` must be non-zero UUIDs. At least one item is
required and at most 100 are allowed, and each item's `quantity` must be between 1
and 1,000 inclusive. Item order is preserved. Bodies over 64 KiB return
`413 Content Too Large`.
The request must contain one valid JSON value.

On success, the service returns `201 Created` with the created order:

```json
{
  "orderId": "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa",
  "customerId": "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb",
  "items": [
    {
      "productId": "cccccccc-cccc-4ccc-8ccc-cccccccccccc",
      "quantity": 2
    }
  ],
  "status": "pending",
  "createdAt": "2026-01-02T03:04:05Z"
}
```

Invalid JSON or order data returns `400 Bad Request`. An order-ID conflict
returns `409 Conflict`. Unexpected failures return `500 Internal Server Error`.
Creation is not idempotent: after a timeout (see below) the order may or may not
have been stored, and repeating the request can create a second order.
Creation returns `pending` after atomically storing the order and an outbox
event in PostgreSQL; a separate process publishes the event to Kafka. No
state-transition API is implemented.
See [order events](order-events.md).

## Retrieve an order

`GET /api/v1/orders/{orderId}` (edge) or `GET /orders/{orderId}` (Orders
service)

Requires the `orders/read` scope.

`orderId` must be a UUID. A found order returns `200 OK` with the same response
shape as order creation. An invalid UUID returns `400 Bad Request`; an unknown
order, or one created by a different subject, returns `404 Not Found`.

## Health and readiness

Both services expose `GET /health` and `GET /ready`. Health reports that the
process is responding. Orders readiness checks its PostgreSQL connection and
returns `503 Service Unavailable` when the database is unavailable. Edge
readiness reports that the edge process is responding; it does not verify
upstream Orders availability.

## Timeouts

Orders allows five seconds for authentication and database work, then returns
`503 Service Unavailable`. Edge allows eight seconds for the whole request, then
returns `504 Gateway Timeout`. An unreachable upstream returns `502 Bad Gateway`.

## Error format

Requests for unknown routes or unsupported methods receive plain-text `404` and
`405` responses from the router. Other API errors use `application/problem+json` with an RFC 9457-style body:

```json
{
  "title": "Bad Request",
  "status": 400,
  "detail": "invalid request body"
}
```
