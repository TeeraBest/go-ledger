# ADR 002: The idempotency record commits with the posting

**Context.** A client that times out cannot know whether its payment succeeded, so it will retry. Checking a cache first and posting second leaves a window where two retries both pass the check, or where a crash separates the money movement from the record of it.

**Decision.** The key, the balance changes and the outbox event are written in one atomic `Store.Post`. In memory that is one mutex; in PostgreSQL it will be one transaction with a unique constraint on the key. Failed attempts are not recorded, so a request rejected for insufficient funds can succeed later with the same key.

**Trade-off.** Redis would be a faster place for keys, but it cannot join the database transaction, so it is not the source of truth here. Keys currently never expire; a production system needs a retention window.
