# ADR 001: Money is an int64 in minor units

**Context.** Floating point cannot represent most decimal amounts exactly, and rounding errors in a ledger are unreconcilable.

**Decision.** Store amounts as `int64` in the currency's minor unit (satang, cents). Reject fractional JSON numbers. Check for overflow before posting.

**Trade-off.** Clients must know each currency's exponent, and FX or interest calculations need an explicit rounding policy elsewhere. A decimal type would be more flexible but adds a dependency and makes it easier to store sub-unit amounts by accident.
