# Transactions Routine

A small Go service that manages cardholder **accounts** and their **transactions**
(purchases, withdrawals and credit vouchers), backed by PostgreSQL.

- Go standard library HTTP server (no framework), `log/slog` structured logs
- PostgreSQL through [pgx](https://github.com/jackc/pgx), schema migrations with [goose](https://github.com/pressly/goose) (applied on startup)
- Exact money handling (integer cents, never `float64`)
- Unit, integration and end-to-end tests; integration tests start a throwaway PostgreSQL with [testcontainers](https://golang.testcontainers.org/)

## Quick start

Requirements: Docker (with Compose), bash and curl. Go 1.26+ is only needed to run the tests
(CI and the Docker image use Go 1.27).

```sh
./run            # builds and starts the API and PostgreSQL, waits until healthy
```

The API listens on <http://localhost:8080> (`API_PORT=9090 ./run` to change it).

```sh
curl -i -X POST localhost:8080/accounts -H 'Content-Type: application/json' -d '{"document_number": "12345678900"}'
curl -i localhost:8080/accounts/1
curl -i -X POST localhost:8080/transactions -H 'Content-Type: application/json' -d '{"account_id": 1, "operation_type_id": 4, "amount": 123.45}'
```

Other commands:

| Command                     | Description                                                  |
|-----------------------------|--------------------------------------------------------------|
| `./run down`                | Stop the containers (data is kept)                           |
| `./run clean`               | Stop the containers and delete the database volume           |
| `./run logs`                | Follow the API logs                                          |
| `./run test`                | Unit tests (no Docker needed)                                |
| `./run test-integration`    | All tests, including against a real PostgreSQL (needs Docker) |
| `./run smoke`               | Quick check of the running API in Docker (after `./run up`)  |

> On Windows, run the script from Git Bash or WSL.

## API

The full contract is in [`api/openapi.yaml`](api/openapi.yaml).

### `POST /accounts` — create an account

```json
{ "document_number": "12345678900" }
```

`201 Created`, with a `Location: /accounts/1` header:

```json
{ "account_id": 1, "document_number": "12345678900" }
```

### `GET /accounts/{accountId}` — retrieve an account

`200 OK`:

```json
{ "account_id": 1, "document_number": "12345678900" }
```

### `POST /transactions` — create a transaction

```json
{ "account_id": 1, "operation_type_id": 1, "amount": 50.0 }
```

`201 Created`:

```json
{
  "transaction_id": 1,
  "account_id": 1,
  "operation_type_id": 1,
  "amount": -50.00,
  "event_date": "2020-01-01T10:32:07.719922Z"
}
```

| `operation_type_id` | Description                | Stored amount |
|---------------------|----------------------------|---------------|
| 1                   | Normal Purchase            | negative      |
| 2                   | Purchase with installments | negative      |
| 3                   | Withdrawal                 | negative      |
| 4                   | Credit Voucher             | positive      |

### `GET /healthz`

`200 {"status":"ok"}` when the database is reachable, `503` otherwise.

### Business rules

- **`amount` is the absolute value** of the operation and must be greater than zero, with at most
  two decimal places. The service derives the sign from the operation type, so clients cannot record
  a purchase as a credit by mistake. Amounts must be plain JSON numbers: `123.45`, not `"123.45"`
  and not exponent notation such as `1.2345e2`.
- **`event_date` is set by the server** (UTC, microsecond precision) when the transaction is created.
- **One account per document number**: a second account for the same `document_number` returns `409`.
  `document_number` must be 1 to 20 digits (fits CPF and CNPJ without formatting characters). It is
  stored exactly as sent, so `"01"` and `"1"` are different documents.
- A transaction must reference an existing account.

### Errors

Errors use [RFC 9457 Problem Details](https://www.rfc-editor.org/rfc/rfc9457) (`application/problem+json`):

```json
{
  "type": "about:blank",
  "title": "Unprocessable Entity",
  "status": 422,
  "detail": "amount must be greater than zero; its sign is derived from operation_type_id"
}
```

| Status | When                                                                                       |
|--------|--------------------------------------------------------------------------------------------|
| `400`  | The request cannot be read: malformed JSON, wrong JSON types, unknown fields, invalid `accountId` |
| `404`  | The account in the URL does not exist                                                      |
| `409`  | The document number is already registered                                                  |
| `413`  | The body is larger than 64 KiB                                                             |
| `422`  | The request is well-formed but breaks a rule: invalid document number, unknown operation type, non-positive amount, unknown `account_id` |
| `500`  | Unexpected failure (details are logged, never returned)                                    |

Notes on request decoding:

- A missing field decodes to its zero value and is then rejected by the business rules, so it
  returns `422` (for example `"amount must be greater than zero"`), as does a `null` body.
- Field names follow Go's `encoding/json` and match case-insensitively (`DOCUMENT_NUMBER` is accepted);
  fields that match no known name are rejected with `400`.
- Unknown routes (`404`) and wrong methods (`405`, with an `Allow` header) are answered by the Go
  router in plain text.

## Design

```
cmd/api/                  entry point: configuration, wiring, graceful shutdown
internal/
  account/                account model, validation and use cases (Service + Repository port)
  transaction/            operation types, sign rule and use cases (Service + Repository port)
  money/                  exact decimal amount type (int64 cents) with JSON encoding
  httpapi/                HTTP handlers, routing, error mapping, middleware
  postgres/               repository implementations, embedded SQL migrations
    postgrestest/         disposable PostgreSQL for integration tests
  config/                 environment configuration
api/openapi.yaml          API contract
```

A request flows **`httpapi` → service (`account` / `transaction`) → `postgres`**. The domain packages
own their rules and declare the small `Repository` interface they need; `httpapi` declares the
service interfaces it consumes. Each layer is therefore tested in isolation with hand-written fakes,
and `cmd/api` is the only place that knows the concrete types.

Decisions worth calling out:

- **Money as integer cents.** `money.Amount` parses the JSON number text directly (no float
  round-trip), rejects more than two decimal places, and is stored as `NUMERIC(19,2)`.
- **The database enforces integrity.** Document-number uniqueness and the account a transaction
  belongs to are guaranteed by a `UNIQUE` constraint and a foreign key. The repositories translate
  those violations into domain errors, so there is no check-then-insert race under concurrent requests.
- **Operation types live in code and in the database.** Behaviour (debit or credit) is defined by the
  Go enum; the seeded `operation_types` table provides referential integrity, and an integration test
  keeps both in sync.
- **400 vs 422.** `400` means the request could not be decoded; `422` means it was understood but
  breaks a business rule.
- **Migrations on startup** with a PostgreSQL advisory lock, so several instances can start at once.
- Transaction IDs come from a PostgreSQL identity column and may have gaps (a failed insert still
  consumes a value). This is normal and harmless.

## Testing

```sh
go test ./...                      # unit tests: domain, money, HTTP layer, config
go test -tags integration ./...    # + repositories and end-to-end HTTP flow against PostgreSQL
```

- **Unit tests** cover validation and the sign rule for every operation type, exact money parsing and
  formatting (including overflow and precision edge cases), and every HTTP status the API can return.
- **Integration tests** (`integration` build tag) start PostgreSQL in Docker with testcontainers, apply
  the real migrations, and test the repositories and the fully wired API over HTTP. They are skipped
  when Docker is not available.

CI (`.github/workflows/ci.yml`) runs `golangci-lint`, all tests with the race detector, and the Docker build.

## Configuration

| Variable           | Default  | Description                           |
|--------------------|----------|---------------------------------------|
| `DATABASE_URL`     | —        | PostgreSQL connection string (required) |
| `HTTP_ADDR`        | `:8080`  | Address the API listens on            |
| `SHUTDOWN_TIMEOUT` | `10s`    | Grace period for in-flight requests on shutdown |

To run the API outside Docker against a local PostgreSQL:

```sh
docker run -d --name transactions-db -p 5432:5432 \
  -e POSTGRES_USER=transactions -e POSTGRES_PASSWORD=transactions -e POSTGRES_DB=transactions \
  postgres:17-alpine
DATABASE_URL='postgres://transactions:transactions@localhost:5432/transactions?sslmode=disable' go run ./cmd/api
```

## Possible next steps

- Idempotency keys on `POST /transactions` so client retries cannot create duplicates
- Listing an account's transactions (the `(account_id, event_date)` index is already in place)
- Authentication, rate limiting, metrics and tracing (OpenTelemetry)
