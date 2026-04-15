# Signed Webhook Challenge

A small Go HTTP service that accepts HMAC-SHA256 signed balance webhooks, prevents replay attacks with timestamps and nonces, and exposes in-memory user balances.

## Requirements

- Go 1.22 or newer.
- `WEBHOOK_SECRET` must be set before starting the service.
- `golangci-lint` is optional locally, but recommended for the documented lint step.
- Race-detector runs on Windows require CGO plus a C compiler such as MSYS2 UCRT64 GCC.

The service stores balances and accepted nonces in memory. Restarting the process clears all balances and replay-protection state.

## Configuration

| Environment variable | Required | Default | Description |
| --- | --- | --- | --- |
| `WEBHOOK_SECRET` | Yes | none | HMAC secret key used to verify webhooks. |
| `ADDR` | No | `:8080` | HTTP listen address. |
| `TIMESTAMP_TOLERANCE` | No | `5m` | Maximum accepted clock skew, parsed with Go duration syntax such as `30s`, `5m`, or `1h`. |

Request bodies are limited to 1 MiB.

## Running

```sh
export WEBHOOK_SECRET="local-secret"
go run ./cmd/webhookd
```

On Windows PowerShell:

```powershell
$env:WEBHOOK_SECRET = "local-secret"
go run ./cmd/webhookd
```

## Signing Format

Each webhook must include:

- `X-Timestamp`: UNIX timestamp in seconds.
- `X-Nonce`: unique nonce for the request.
- `X-Signature`: hex-encoded HMAC-SHA256 signature.

The signed payload is exactly:

```text
X-Timestamp + "\n" + X-Nonce + "\n" + raw request body
```

The HMAC key is `WEBHOOK_SECRET`.

Example:

```sh
BODY='{"user":"alice","asset":"BTC","amount":"0.1"}'
TIMESTAMP="$(date +%s)"
NONCE="$(uuidgen)"
SIGNATURE="$(printf '%s\n%s\n%s' "$TIMESTAMP" "$NONCE" "$BODY" | openssl dgst -sha256 -hmac "$WEBHOOK_SECRET" -binary | xxd -p -c 256)"

curl -i http://localhost:8080/webhook \
  -X POST \
  -H "Content-Type: application/json" \
  -H "X-Timestamp: $TIMESTAMP" \
  -H "X-Nonce: $NONCE" \
  -H "X-Signature: $SIGNATURE" \
  -d "$BODY"
```

## API

### `POST /webhook`

Accepted JSON body:

```json
{
  "user": "alice",
  "asset": "BTC",
  "amount": "0.1"
}
```

Amounts are parsed with `github.com/shopspring/decimal`, so balances avoid `float64` precision loss. Positive, negative, and zero decimal strings are accepted.

Common responses:

- `200 OK`: webhook accepted and applied to the ledger.
- `400 Bad Request`: malformed JSON, missing fields, invalid timestamp format, or invalid amount.
- `401 Unauthorized`: missing or invalid signature, or timestamp outside tolerance.
- `409 Conflict`: nonce replay.
- `413 Request Entity Too Large`: body exceeds 1 MiB.
- `405 Method Not Allowed`: endpoint called with the wrong HTTP method.

### `GET /balance/{user}`

Example:

```sh
curl -i http://localhost:8080/balance/alice
```

Response:

```json
{
  "user": "alice",
  "balances": {
    "BTC": "0.3"
  }
}
```

Unknown users return an empty `balances` object.

## Replay Protection

The timestamp must be within the configured tolerance of the server clock. The nonce store records accepted nonces in memory and rejects reused nonces within the same tolerance window. The nonce store is protected by a mutex and performs check-and-record atomically so concurrent requests cannot race.

## Logging And Telemetry

Logs are structured JSON through `log/slog`. Each request gets an `X-Request-ID` response header. If the client sends `X-Request-ID`, the service reuses it; otherwise it generates one.

Telemetry is exposed at:

```text
GET /debug/vars
```

Counters include accepted webhooks, rejected requests by reason, balance requests, and unexpected errors.

## Verification

Run tests:

```sh
go test ./...
```

Run tests with the race detector:

```sh
go test -race ./...
```

Run opt-in stress tests:

```sh
RUN_STRESS=1 go test -run Stress ./internal/server
```

On Windows PowerShell:

```powershell
$env:RUN_STRESS = "1"
go test -run Stress ./internal/server
```

Run stress tests with the race detector:

```powershell
$env:Path = "C:\msys64\ucrt64\bin;$env:Path"
$env:CGO_ENABLED = "1"
$env:RUN_STRESS = "1"
go test -race -run Stress ./internal/server
```

Run lint:

```sh
golangci-lint run ./...
```

The repository includes `.golangci.yml`; install `golangci-lint` separately if it is not available on your machine.
