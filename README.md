# go-ledger

[![CI](https://github.com/TeeraBest/go-ledger/actions/workflows/ci.yml/badge.svg)](https://github.com/TeeraBest/go-ledger/actions/workflows/ci.yml)

A small double-entry payments ledger in Go, built around one question:
**what happens when a client times out and retries a payment?**

No dependencies outside the standard library.

## Guarantees

| Guarantee | How | Proven by |
|---|---|---|
| A retried payment moves money once | `Idempotency-Key`, stored atomically with the posting | `TestConcurrentRetriesPostOnce` (200 parallel retries) |
| A key can't be reused for a different payment | Original request is compared on replay | `TestKeyReuseWithDifferentBody` |
| No double spend | Balance check and debit share one critical section | `TestNoDoubleSpend` (500 parallel debits) |
| Money is never created or lost | Every transfer is a balanced debit and credit | `TestMoneyIsConserved` (20,000 random attempts) |
| A broker outage doesn't lose events | Transactional outbox, at-least-once relay | `TestFlushResumesAfterBrokerFailure` |
| Dependencies point inward | Import rules per layer, checked in CI | `TestInwardOnlyDependencies` |

## Design

```mermaid
sequenceDiagram
    participant C as Client
    participant A as HTTP API
    participant S as Store
    participant R as Outbox relay
    participant B as Publisher
    C->>A: POST /v1/transfers (Idempotency-Key)
    A->>S: Post(key, request)
    alt key is new
        S->>S: debit + credit + key + event (atomic)
        A-->>C: 201 Created
    else same key, same request
        A-->>C: 200 OK, Idempotent-Replay: true
    else same key, different request
        A-->>C: 422
    end
    R->>S: Pending()
    R->>B: Publish(event)
    R->>S: MarkPublished(id)
```

Decisions and trade-offs are in [docs/adr](docs/adr).

## Run it

```sh
go run ./cmd/server

curl localhost:8080/v1/accounts -d '{"id":"bank","currency":"THB","allow_negative":true}'
curl localhost:8080/v1/accounts -d '{"id":"alice","currency":"THB"}'

# Run this twice: 201 the first time, 200 with the same transfer the second.
curl -i localhost:8080/v1/transfers -H 'Idempotency-Key: demo-1' \
  -d '{"from":"bank","to":"alice","amount":50000,"currency":"THB"}'
```

Test with `go test -race -cover ./...`

## Scope

This is a portfolio project, not a production ledger. Today the store is in-memory,
events are published to the log, and there is no authentication.

- [x] Double-entry posting, idempotency, outbox, race-tested
- [ ] PostgreSQL store behind the existing `Store` interface
- [ ] Kafka publisher behind the existing `Publisher` interface
- [ ] Redis rate limiting
- [ ] Load test results
