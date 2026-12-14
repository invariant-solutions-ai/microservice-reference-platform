# Copyright 2026 Invariant Solutions LLC
# SPDX-License-Identifier: Apache-2.0

$ErrorActionPreference = "Stop"

$edgePort = if ($env:EDGE_PORT) { $env:EDGE_PORT } else { "8080" }
$ordersPort = if ($env:ORDERS_PORT) { $env:ORDERS_PORT } else { "8081" }
$edgeUrl = "http://127.0.0.1:$edgePort"
$ordersUrl = "http://127.0.0.1:$ordersPort"

function Wait-Ready {
    param([string]$Url)

    for ($attempt = 0; $attempt -lt 30; $attempt++) {
        try {
            $response = Invoke-WebRequest -Uri $Url -TimeoutSec 2
            if ($response.StatusCode -eq 200) { return }
        } catch {
            Start-Sleep -Seconds 1
        }
    }
    throw "Service did not become ready: $Url"
}

Wait-Ready "$edgeUrl/ready"
Wait-Ready "$ordersUrl/ready"

$running = @(docker compose ps --status running --services)
if ($LASTEXITCODE -ne 0) { throw "Failed to inspect Compose services" }
foreach ($service in @("edge", "orders", "outbox-publisher", "postgres", "kafka", "otel-collector")) {
    if ($running -notcontains $service) { throw "Compose service is not running: $service" }
}

foreach ($service in @("edge", "orders", "outbox-publisher")) {
    $container = docker compose ps -q $service
    if ($LASTEXITCODE -ne 0 -or -not $container) { throw "Container not found: $service" }
    $user = docker inspect --format '{{.Config.User}}' $container
    if ($LASTEXITCODE -ne 0 -or $user -ne "nonroot:nonroot") {
        throw "Container is not configured to run as nonroot: $service"
    }
}

function Get-LocalToken {
    param([string]$Subject)

    $token = docker compose exec -T edge /local-token -subject $Subject
    if ($LASTEXITCODE -ne 0 -or -not $token) { throw "Failed to mint a local token" }
    return $token
}

function Invoke-Edge {
    param([string]$Path, [string]$Method = "Get", [string]$Token, [string]$Body)

    $request = @{ Uri = "$edgeUrl$Path"; Method = $Method; SkipHttpErrorCheck = $true; TimeoutSec = 15 }
    if ($Token) { $request.Headers = @{ Authorization = "Bearer $Token" } }
    if ($Body) { $request.Body = $Body; $request.ContentType = "application/json" }
    return Invoke-WebRequest @request
}

function Assert-Status {
    param($Response, [int]$Expected, [string]$Action)

    if ($Response.StatusCode -ne $Expected) {
        throw "$Action returned $($Response.StatusCode), want $Expected"
    }
}

function Wait-Event {
    param([string]$OrderId)

    for ($attempt = 0; $attempt -lt 6; $attempt++) {
        # The consumer stops, and reports an error, when no more events arrive.
        $events = @(docker compose exec -T kafka /opt/kafka/bin/kafka-console-consumer.sh `
            --bootstrap-server kafka:9092 --topic orders.events --from-beginning --timeout-ms 5000 2>$null)
        foreach ($line in $events) {
            if ($line -like "*`"orderId`":`"$OrderId`"*" -and $line -like "*`"eventType`":`"order.created`"*") { return }
        }
    }
    throw "No order.created event was published for order $OrderId"
}

$body = @{
    customerId = "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb"
    items = @(
        @{ productId = "dddddddd-dddd-4ddd-8ddd-dddddddddddd"; quantity = 1 },
        @{ productId = "cccccccc-cccc-4ccc-8ccc-cccccccccccc"; quantity = 2 }
    )
} | ConvertTo-Json -Depth 4 -Compress
$ordersPath = "/api/v1/orders"
$owner = Get-LocalToken "user-a"
$other = Get-LocalToken "user-b"

Assert-Status (Invoke-Edge $ordersPath -Method Post -Body $body) 401 "Unauthenticated create"
$createdResponse = Invoke-Edge $ordersPath -Method Post -Body $body -Token $owner
Assert-Status $createdResponse 201 "Create"
$created = $createdResponse.Content | ConvertFrom-Json
if (-not $created.orderId) { throw "Order creation returned no order ID" }

$orderPath = "$ordersPath/$($created.orderId)"
$before = Invoke-Edge $orderPath -Token $owner
Assert-Status $before 200 "Owner read"
if ($before.Content -cne $createdResponse.Content) { throw "Retrieved order differs from the created order" }
Assert-Status (Invoke-Edge $orderPath -Token $other) 404 "Another user's read"
Wait-Event $created.orderId

docker compose restart orders
if ($LASTEXITCODE -ne 0) { throw "Failed to restart Orders" }
Wait-Ready "$ordersUrl/ready"
$after = Invoke-Edge $orderPath -Token $owner
Assert-Status $after 200 "Read after restart"
if ($before.Content -cne $after.Content) { throw "Order changed after Orders restarted" }

# An order committed while the publisher is down is published after it returns.
docker compose stop outbox-publisher
if ($LASTEXITCODE -ne 0) { throw "Failed to stop the outbox publisher" }
$pendingResponse = Invoke-Edge $ordersPath -Method Post -Body $body -Token $owner
Assert-Status $pendingResponse 201 "Create without a publisher"
docker compose start outbox-publisher
if ($LASTEXITCODE -ne 0) { throw "Failed to start the outbox publisher" }
Wait-Event ($pendingResponse.Content | ConvertFrom-Json).orderId

Write-Host "Container smoke test passed: authentication, ownership, persistence, and event publication."
