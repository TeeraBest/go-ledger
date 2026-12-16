# go-ledger specification

Status: current for the in-memory build. Behaviour described here is enforced by the tests named in [Acceptance](#acceptance).

## 1. Purpose

go-ledger is a double-entry ledger for money movement between accounts. Its
main job is to make client retries safe: a client that times out can resend a
transfer with the same `Idempotency-Key` and must never move money twice.

## 2. Glossary

| Term | Meaning |
|---|---|
| Account | A named balance in one currency. Balances are `int64` in minor units (satang, cents). |
| Transfer | One money movement from `from` to `to`. It produces exactly two entries that sum to zero. |
| Entry | One account's signed change within a transfer. The debit is negative and the credit is positive. |
| Idempotency key | Client-supplied string, at most 255 bytes, that identifies one logical payment. |
| Outbox event | A `transfer.posted` record written in the same atomic step as the transfer, delivered to a broker later. |

## 3. API

All bodies are JSON. Unknown fields and trailing data after the JSON value are rejected. Request bodies are limited to 64 KiB.

| Method and path | Request | Success | Errors |
|---|---|---|---|
| `GET /healthz` | none | `200 {"status":"ok"}` | none |
| `POST /v1/accounts` | `{"id","currency","allow_negative"}` | `201` account with `balance: 0` | `400` invalid, `409` id exists |
| `GET /v1/accounts/{id}` | none | `200` account | `404` unknown account |
| `POST /v1/transfers` | header `Idempotency-Key`, body `{"from","to","amount","currency"}` | `201` new transfer, or `200` with `Idempotent-Replay: true` for a replay | `400` missing key, malformed or invalid input; `404` unknown account; `422` insufficient funds, currency mismatch, key reused with a different request, or balance overflow |

An error body is `{"error": "<message>"}`. A `500` returns the message `internal error` and logs the cause server-side.

### 3.1 Transfer response

```json
{
  "id": "9f2c...",
  "currency": "THB",
  "entries": [
    {"account_id": "bank",  "amount": -50000},
    {"account_id": "alice", "amount":  50000}
  ],
  "created_at": "2026-12-16T12:00:00Z"
}
```

## 4. Rules

### 4.1 Money

- `amount` is a positive JSON integer in minor units. Fractional numbers (`5.5`) are rejected with `400`.
- Every posting is checked for `int64` overflow before any balance changes.
- A currency is three uppercase ASCII letters. Both accounts must have the transfer's currency.
- The sum of all balances is unchanged by any transfer (conservation).

### 4.2 Accounts

- `id` must be non-empty and unique. `currency` must be valid. `balance` must be `0` when an account is created.
- An account with `allow_negative: false` cannot be debited below zero. Accounts with `allow_negative: true` can (for example, a settlement or bank account).

### 4.3 Transfers

- `from` and `to` must differ and must both exist.
- Validation that needs no state (empty fields, same account, bad currency, non-positive amount) runs first and returns `400`.
- A rejected transfer changes no balance, writes no idempotency record and produces no outbox event. A client may retry a rejected request with the same key and succeed later once funds exist.

### 4.4 Idempotency

- The first successful `Post` with a key stores the key, the request and the transfer.
- A later `Post` with the same key and an identical request returns the original transfer with `replayed = true` and creates nothing new.
- A later `Post` with the same key and a different request returns `422`. The original transfer is not changed.
- Keys do not expire in this build. A production store needs a retention window (see ADR 002).

### 4.5 Atomicity

Balance changes, the idempotency record and the outbox event commit together or not at all. A crash cannot leave money moved without a key, or a key without money moved.

### 4.6 Outbox

- Events are published in the order they were posted.
- An event is marked published only after the broker accepts it. Delivery is therefore at-least-once.
- A publish failure stops the flush. The next flush resumes at the same event.
- Consumers must deduplicate on `transfer.id`.

## 5. Non-functional requirements

| Area | Requirement |
|---|---|
| Concurrency | No double spend under concurrent debits. Concurrent retries with one key post once. |
| Correctness | Money is conserved over any sequence of transfers. |
| Input safety | Bodies are size-limited. Unknown fields are rejected. Keys are length-limited. |
| Dependencies | Standard library only. |
| Operability | Graceful shutdown with a 10 second drain. Outbox relay ticks every 500 ms. |

## 6. Out of scope

- Authentication and authorization (the README lists this as a known gap).
- Rate limiting.
- Durable storage. The current store is in memory and lost on restart.
- A real message broker. The current publisher writes events to the log.
- Currency exponents, FX and interest. Clients own rounding.

## 7. Acceptance

Each rule above is covered by at least one test.

| Rule | Test |
|---|---|
| 4.4 one money movement per key under concurrency | `internal/store/memory: TestConcurrentRetriesPostOnce` |
| 4.4 same key, different request returns 422 | `internal/store/memory: TestKeyReuseWithDifferentBody`, `internal/httpapi: TestAPI/key reuse` |
| 4.4 safe retry returns the original | `internal/store/memory: TestRetryReturnsOriginalTransfer`, `internal/httpapi: TestAPI/safe retry` |
| 4.1 and 4.3 no double spend | `internal/store/memory: TestNoDoubleSpend` |
| 4.1 conservation | `internal/store/memory: TestMoneyIsConserved` |
| 4.1 overflow | `internal/store/memory: TestOverflow` |
| 4.3 rejected transfers have no side effects | `internal/store/memory: TestPostRejects` |
| 4.1 fractional amounts rejected | `internal/httpapi: TestAPI/float amount` |
| 3 input limits | `internal/httpapi: TestAPI/two JSON values, key too long` |
| 4.6 outbox resumes after broker failure | `internal/outbox: TestFlushResumesAfterBrokerFailure` |
| 5 dependency rules | `internal/arch: TestInwardOnlyDependencies` |

Decisions behind these rules are recorded in [docs/adr](adr). The package layout is described in [ARCHITECTURE.md](ARCHITECTURE.md).
