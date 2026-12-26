# Design notes

This is the reasoning behind ExactChange — the decisions, the tradeoffs, and the
things deliberately left out. If you're reviewing the code, start here.

## The one idea

A payment system has exactly one promise on the money path:

> credit **exactly** what was paid — once, and for the right amount.

ExactChange turns that promise into an executable check. Every scenario ends in
the same comparison: `credited == expected`. That single invariant is why the
tool is legible to a non-engineer (paid ₦500, credited ₦1,000 — wrong) and
precise enough for CI (exit non-zero when they differ).

## Architecture

```
            CLI  ─┐                        ┌─ text / markdown / html / json
                  ├─ scenario.RunAll(client) ─ report.FromResults ─┤
   web dashboard ─┘        │                                       └─ store (SQLite)
                           ▼
                     HTTP client ── signed webhooks ──▶ target (mockbank, or real staging)
                           ▲
                     reads /balance
```

- **`internal/money`** — amounts are `int64` kobo. No floats touch money, ever.
- **`internal/scenario`** — the HTTP client, the `Scenario` type, the catalog,
  and `RunAll`. This is the engine.
- **`internal/mockbank`** — a practice target whose one function (`credit`) is
  right or wrong depending on mode. It exists so the bug is reproducible offline.
- **`internal/report`** — one `Run`/`Finding` DTO, four renderers. The single
  source of truth for how a result looks.
- **`internal/store`** — a `Store` interface with a SQLite implementation.
- **`internal/api`** + **`web`** — the dashboard. No business logic; it calls the
  same `RunAll` and renderers the CLI does.

The important line is that **the CLI and the web app share `scenario.RunAll` and
`report`.** They can never disagree about what a test does or how a result reads,
because there is only one implementation of each.

## Decisions and tradeoffs

**Money is `int64` minor units, never a float.** `0.1 + 0.2 != 0.3` in binary;
fractions of a kobo lost per transaction become real losses at scale. Integers
are exact. Formatting to `₦x.xx` happens only at the edge, for humans.

**Black-box over HTTP, not a code scanner.** ExactChange learns nothing about the
target's source. It signs like a real provider (HMAC-SHA512, as Paystack does)
and observes the balance. The upside is huge: a scenario written against
`mockbank` runs **unchanged** against a real staging endpoint. The cost is that
it needs a readable balance (or an equivalent oracle), which a real target must
expose to the test harness — see "Pointing at a real target".

**A test is data.** A `Scenario` is a name, a plain description, an `Expect`
string, and a `Run` func. Adding one is a single value in `catalog.go`. There is
no scenario framework to learn and nothing else to touch — the design scales by
addition, not modification.

**The race is produced, not hoped for.** `Client.Burst` builds every goroutine
first and releases them on one channel, so the duplicate requests leave together.
This is the software analogue of the HTTP single-packet attack. The practice
server's `racy` mode adds a realistic check-then-write window so the race is
*reliable* in tests and CI — flaky security tests are worse than none.

**Three practice modes, because "looks fixed" is the trap.** `naive` fails the
obvious duplicate test. `racy` *passes* the obvious test — it dedupes — but still
loses the concurrent race. `fixed` is correct. The `racy` mode is the whole
argument for why you test concurrency, not just duplicates.

**The signing secret is never persisted.** It is used in memory for the duration
of a run and then dropped; only results are stored. A security tool that leaks
the secret it was given has failed on its own terms.

## Storage: SQLite now, Postgres by the same interface

The default store is SQLite via a **pure-Go driver** (`modernc.org/sqlite`), so
the whole thing builds and runs with no C compiler and no database server — clone
and `go run`. Runs and findings are two normalized tables written in one
transaction (`schema.go`), so a reader never sees a half-written run.

For a multi-user deployment, a Postgres implementation drops in behind the same
`store.Store` interface; the schema is written in portable SQL (swap
`AUTOINCREMENT` for an identity column). SQLite is the verified default because
it makes the project runnable anywhere; Postgres is the production swap.

## Security posture (within reason)

- Signatures are verified over the raw body with a **constant-time** comparison
  before any field is read; a forged body credits nothing. (`ForgedAmount` tests
  exactly this.)
- The dashboard binds **loopback** by default and accepts only `http(s)` targets.
- Request bodies are size-limited; logs record method/path/status only, never
  bodies or query strings, so a secret can't land in a log line.
- Sensitive-by-design: the tool sends attacker-shaped traffic, so it refuses to
  pretend otherwise — it is for systems you own or are authorised to test.

## Pointing at a real target

A real endpoint differs from `mockbank` in two places only:

1. **The webhook shape and signature.** Today the client speaks one Paystack-like
   JSON shape. A real provider adapter is a small, well-bounded change in
   `client.go` (body builder + signature header name/algorithm).
2. **The balance oracle.** `mockbank` exposes `GET /balance`. A real system needs
   to give the harness a way to read the post-condition — a staging admin
   endpoint, a test-account balance API, or a direct read of a test ledger row.

Both are isolated by design, which is the point of the black-box boundary.

## Deliberately out of scope

- **No production testing.** Idempotency and race tests create duplicate value by
  construction; they belong in staging with test keys.
- **No third-party scanning without authorisation.** The tool is scoped to
  systems you own or are explicitly permitted to test.
- **Not a web application firewall or a runtime defence.** It is a pre-ship check,
  not a production control.

## What's next

- A provider adapter layer (Paystack, Flutterwave, Monnify) selected by a flag.
- Optional timestamp + tolerance on the signature, to model Stripe-style replay
  windows in addition to reference idempotency.
- A Postgres store implementation and a `docker-compose.yml` for the dashboard.
