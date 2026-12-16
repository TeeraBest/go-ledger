# ADR 003: Layers point inward, and a test enforces it

**Context.** The first version put the domain, the in-memory store and the HTTP handler in ways that made it unclear what depended on what. A PostgreSQL store is planned, and it must be possible to add it without touching the business rules. A dependency rule that only exists in a diagram erodes as the code grows.

**Decision.** The domain (`internal/ledger`) imports only the standard library. The application relay (`internal/outbox`) and the HTTP adapter (`internal/httpapi`) import only the domain. The in-memory store (`internal/store/memory`) implements the domain's `Store` port and imports only the domain. Only `cmd/server` imports everything. `internal/arch` parses the import declarations of each package and fails `go test` on any dependency outside its allowed list. CI runs it.

**Trade-off.** More packages and a small test to maintain. The domain still carries JSON struct tags, which is a known leak (see ARCHITECTURE 6). Fixing it means adding DTOs in `httpapi`, which is more code for the same behaviour. We accept the leak for now and record it rather than hide it.
