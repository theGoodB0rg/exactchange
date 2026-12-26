# ExactChange — how to present it

A pocket guide for talking about this project in an interview or a README skim.

## The 30-second version

> Crediting a customer twice for one payment is one of the most common and most
> expensive bugs in fintech — providers retry webhooks, and attackers replay
> them. ExactChange is a Go tool that fires that exact trouble at a checkout and
> reports, in plain money, whether the balance came out right: *paid ₦500,
> credited ₦1,000 — fail*. It runs in CI and fails the build when money can leak.

## The 2-minute live demo

Three terminals, about a minute. The story is the three practice modes.

```bash
# 1) the common bug: a handler that credits every delivery
go run ./cmd/mockbank -mode naive -addr 127.0.0.1:8099
go run ./cmd/exactchange -target http://127.0.0.1:8099
#    → duplicate, race, replay all FAIL; forged amount PASS (integrity holds)

# 2) the trap: a handler that DEDUPES but not atomically
go run ./cmd/mockbank -mode racy -addr 127.0.0.1:8099
go run ./cmd/exactchange -target http://127.0.0.1:8099
#    → the simple duplicate test PASSES, but the concurrent race still FAILS
#    → this is the point: "looks fixed" is not fixed

# 3) correct: check-and-credit atomically
go run ./cmd/mockbank -mode fixed -addr 127.0.0.1:8099
go run ./cmd/exactchange -target http://127.0.0.1:8099
#    → exact change on every scenario
```

Then the dashboard, for the visual:

```bash
go run ./cmd/exactchange-server        # http://127.0.0.1:7070
```

Run a test in the browser; the "money created out of nothing" counter animates
up, each scenario shows paid-in vs credited, and the report exports to HTML.

**The line that lands:** on `racy` mode — *"it passed the obvious duplicate test,
but ExactChange still caught the race a naive dedupe check misses."*

## Talking points — Go backend role

- **Concurrency done on purpose.** `Client.Burst` releases N goroutines on one
  channel so requests leave together — a deliberate race, not an accident. The
  practice server reproduces the check-then-write window so the test is reliable.
- **Correct money handling.** `int64` kobo throughout; floats never touch money.
- **Clean boundaries.** One `Scenario` type; one `report` DTO with four
  renderers; a `Store` interface with a SQLite implementation and a documented
  Postgres path. The CLI and the web app share one engine.
- **Production hygiene.** Context timeouts, size-limited bodies, constant-time
  signature checks, transactional writes, loopback binding, tests at every layer,
  and CI that *proves the tool catches the bug* (not just that it compiles).
- **Zero third-party dependencies in the CLI.** The SQLite driver is pure Go.

## Talking points — penetration-testing role

- **A real vulnerability class, end to end.** Broken idempotency on the webhook
  path: duplicate delivery, concurrent race, and attacker replay — found, and
  each one ends in the concrete fix (unique constraint / row lock).
- **Attacker modelling.** Signed-but-replayed vs signed-and-tampered are
  different attacks; the catalog separates them and shows why a valid signature
  proves authenticity, not uniqueness.
- **Reporting.** See `docs/sample-finding.md` for a finding written the way a
  client report reads: severity, impact, reproduction, evidence, remediation.
- **Judgment.** The tool refuses production by convention, scopes to authorised
  targets, and never persists the secret it is handed.

## What I'd build next (shows direction)

- A provider adapter layer so it points at real Paystack/Flutterwave/Monnify
  staging endpoints by a flag.
- Timestamp + tolerance signatures to model Stripe-style replay windows.
- A Postgres store and a one-command `docker-compose` for the dashboard.

## Honest limits (say these before you're asked)

- Race tests are inherently probabilistic; the design widens the window to make
  them reliable, but a real target's timing differs.
- Against a real endpoint you must give the harness a balance oracle (a staging
  read path). That's a deliberate consequence of staying black-box.
