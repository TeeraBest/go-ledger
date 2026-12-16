# ADR 004: Events are delivered at least once, in posting order

**Context.** A transfer must not be lost when the broker is down, and downstream systems need to see transfers in the order they happened. Publishing inside the posting transaction would tie every transfer to broker availability.

**Decision.** `Store.Post` appends a `transfer.posted` event in the same atomic step as the balance change (ADR 002). A relay reads pending events oldest first, publishes each one, and marks it published only after the broker accepts it. On the first publish failure the relay stops and resumes at the same event on its next tick. Consumers deduplicate on `transfer.id`.

**Trade-off.** A crash between a successful `Publish` and `MarkPublished` publishes that event again, so consumers must be idempotent. Exactly-once would need transactional coordination with the broker, which costs more than the duplicate-handling rule. A single relay also serialises delivery, so one slow broker call delays every later event. That is acceptable for this scale and is the first thing to revisit if throughput matters.
