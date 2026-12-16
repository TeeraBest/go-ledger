# go-ledger architecture

This document describes how the code is organised and why. The business rules are in [SPEC.md](SPEC.md). Each significant decision is recorded in [docs/adr](adr).

## 1. Context

```mermaid
flowchart LR
    Client -->|HTTP JSON| API[httpapi]
    API --> Domain[ledger]
    Store[store/memory] -. implements .-> Domain
    API -->|Store port| Store
    Relay[outbox] -->|Source port| Store
    Relay -->|Publisher port| Broker[(Broker, log today)]
    Main[cmd/server] -. wires .-> API
    Main -. wires .-> Relay
    Main -. creates .-> Store
```

## 2. Layers and packages

Dependencies point inward. Ports (interfaces) are declared by the layer that needs them, and adapters implement them from outside.

| Layer | Package | Responsibility | May import |
|---|---|---|---|
| Domain | `internal/ledger` | Accounts, transfers, entries, validation rules, the `Store` port and error values | standard library only |
| Application | `internal/outbox` | Relay: publish pending events in order, mark them after the broker accepts | `internal/ledger` |
| Interface adapter | `internal/httpapi` | HTTP routing, JSON decoding and encoding, mapping errors to status codes | `internal/ledger` |
| Infrastructure adapter | `internal/store/memory` | Concurrency-safe in-memory `ledger.Store` and outbox source | `internal/ledger` |
| Composition root | `cmd/server` | Creates the store, wires the handler and relay, owns signals and shutdown | everything |

The rules in the table are enforced by `internal/arch`, which runs under `go test ./...` in CI. A violation fails the build.

### 2.1 Ports

- **`ledger.Store`** is the persistence port. `Post` must be atomic (see SPEC 4.5). `memory.Store` implements it.
- **`outbox.Source`** and **`outbox.Publisher`** are declared in `outbox`, because the relay is the consumer. `memory.Store` satisfies `Source`. The current publisher logs events.

## 3. Request flow

### 3.1 New transfer

```mermaid
sequenceDiagram
    participant C as Client
    participant A as httpapi
    participant S as memory.Store
    C->>A: POST /v1/transfers (Idempotency-Key, body)
    A->>A: decode strictly (unknown fields, trailing data)
    A->>S: Post(key, request)
    S->>S: validate key and request
    S->>S: lock, check key, accounts, currency, funds, overflow
    S->>S: debit, credit, record key, append outbox event
    S-->>A: transfer, replayed=false
    A-->>C: 201 Created, transfer JSON
```

### 3.2 Safe retry

```mermaid
sequenceDiagram
    participant C as Client
    participant A as httpapi
    participant S as memory.Store
    C->>A: POST /v1/transfers (same key, same body)
    A->>S: Post(key, request)
    S->>S: lock, key found, request identical
    S-->>A: original transfer, replayed=true
    A-->>C: 200 OK, Idempotent-Replay: true
```

### 3.3 Key reused with a different body

```mermaid
sequenceDiagram
    participant C as Client
    participant A as httpapi
    participant S as memory.Store
    C->>A: POST /v1/transfers (same key, different amount)
    A->>S: Post(key, request)
    S->>S: lock, key found, request differs
    S-->>A: ErrKeyReused
    A-->>C: 422 Unprocessable Entity
```

### 3.4 Outbox flush with a broker failure

```mermaid
sequenceDiagram
    participant R as outbox relay (tick, 500 ms)
    participant S as memory.Store
    participant B as Publisher
    R->>S: Pending()
    S-->>R: events, oldest first
    loop each event, in order
        R->>B: Publish(event)
        alt broker accepts
            B-->>R: ok
            R->>S: MarkPublished(id)
        else broker fails
            B-->>R: error
            R-->>R: stop; retry on next tick
        end
    end
```

### 3.5 Account creation

```mermaid
sequenceDiagram
    participant C as Client
    participant A as httpapi
    participant S as memory.Store
    C->>A: POST /v1/accounts
    A->>S: CreateAccount(account)
    alt valid and new
        S-->>A: nil
        A-->>C: 201 Created
    else id exists
        S-->>A: ErrExists
        A-->>C: 409 Conflict
    else invalid
        S-->>A: ErrInvalid
        A-->>C: 400 Bad Request
    end
```

## 4. Concurrency model

- `memory.Store` uses one mutex. Every `Post` runs its checks and its writes inside the lock, so no two transfers can see the same balance.
- The outbox relay runs in one goroutine, so events are published in order without extra coordination.
- Locking one store for everything is simple and correct. It limits throughput to one writer. PostgreSQL, with a transaction and a unique key constraint, is the planned path to concurrency across writers.

## 5. Failure modes

| Failure | Behaviour |
|---|---|
| Client times out and retries | Same key returns the original transfer (3.2). |
| Client reuses a key for a new payment | `422`. The new request is not posted (3.3). |
| Process crashes after posting, before the response | Balances and outbox event are already committed. The client's retry replays the original. |
| Broker down | Relay stops at the failing event and keeps the rest. Events are not lost (3.4). |
| Crash between `Publish` and `MarkPublished` | The event is published again. Consumers deduplicate on `transfer.id`. |
| Process restart | All state is lost. Durable storage is not implemented. |
| Unexpected error | `500` with a generic message. The cause is logged. |

## 6. Known gaps

These are recorded so they are not mistaken for decisions.

- **JSON tags on domain types.** `ledger.Account`, `TransferRequest` and `Transfer` carry `json` tags, so the wire format leaks into the domain. Moving to DTOs in `httpapi` is the next refactor.
- **Outbox removal is linear.** `MarkPublished` removes one event from a slice, which is O(n) per event. Fine for the in-memory store; a database removes it with an index.
- **No key expiry.** Keys are kept forever (ADR 002).
- **No authentication or rate limiting.**

## 7. Path to PostgreSQL

The planned adapter lives in `internal/store/postgres` and implements `ledger.Store` without any change to `ledger` or `httpapi`:

- `Post` runs in one transaction: insert the key with a unique constraint, update both balances with a row lock, insert the entries, insert the outbox row.
- A unique-constraint violation on the key is read as a replay, not an error, and the stored request is compared as now.
- The outbox relay gets a `Source` backed by the outbox table. The relay code does not change.

Adding that adapter is the test of this architecture: if it needs changes in `ledger` or `httpapi`, the boundary has leaked.
