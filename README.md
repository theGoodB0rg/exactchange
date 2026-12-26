# ExactChange

**Does your checkout give exact change?**

[![CI](https://github.com/theGoodB0rg/exactchange/actions/workflows/ci.yml/badge.svg)](https://github.com/theGoodB0rg/exactchange/actions/workflows/ci.yml)
[![Go](https://img.shields.io/badge/Go-1.26-00ADD8?logo=go&logoColor=white)](go.mod)
[![License: MIT](https://img.shields.io/badge/License-MIT-yellow.svg)](LICENSE)

### ▶ [Try the live demo](https://thegoodb0rg.github.io/exactchange/) — runs in your browser, no setup

Flip the target from *naïve* to *correct* and watch the double-credit disappear.
The demo simulates the endpoint in your browser; the Go tool below runs the same
checks over HTTP against real endpoints.

A customer pays ₦500. A correct payment system credits ₦500 — not ₦1,000, not
₦0. ExactChange fires the kind of trouble real networks and real attackers create
at a payment endpoint, then checks one thing:

> **the balance afterwards equals what was actually paid in.**

That single invariant is the whole tool. Every surface — CLI, web dashboard,
exported report — leads with the money (*paid in vs credited*), so the result is
readable by anyone. The reasons and the fixes sit underneath, for the engineer.

```
▶ Two confirmations raced each other
  The same signed confirmation is delivered 20 times at the exact same moment.
  A correct system should: credit the payment exactly once, even under a burst.

  Paid in:   ₦500.00
  Credited:  ₦10,000.00   ✗
  Leak:      ₦9,500.00 created out of nothing
  VERDICT: FAIL — the balance does not match what was paid.
  Why: check-then-credit is not atomic: concurrent copies all read
       "not yet processed" before any has written the record
  Fix: make the check and the credit one atomic operation — a unique
       constraint on the reference, or a row lock held across both
```

The run exits non-zero when money can leak, so it fails a CI build.

## Why this matters

Crediting a payment twice is one of the most common — and most expensive — bugs
in fintech. Providers like Paystack retry webhook delivery until they get a
`200`, so the same signed event legitimately arrives more than once; an attacker
who captures one copy can replay it on purpose. If the handler isn't *idempotent*
(safe to run twice), the wallet is credited twice. Public examples run from a
patched double-spend in FOSSBilling to a 2024 bank glitch where customers
withdrew tens of millions they didn't have.

## What it checks

**Money — does the balance come out right?**

| Scenario | What happens | A correct system… |
|---|---|---|
| **Paid once, confirmation arrived twice** | provider retries the webhook | credits once |
| **Two confirmations raced each other** | 20 duplicates delivered together | credits once, even under a burst |
| **An old receipt was replayed later** | attacker replays a captured copy | ignores the replay |
| **Someone inflated the amount on a receipt** | attacker edits the amount, no secret | rejects it, credits nothing |

**Endpoint — does the webhook keep its secrets?**

| Scenario | What happens | A correct system… |
|---|---|---|
| **The error message told me too much** | a bad request triggers an error | replies generically — no stack trace, no secret |
| **A crafted reference reached the database** | a reference carries a SQL metacharacter | treats it as data — no DB error surfaces (error-based SQLi) |

Money scenarios report *paid in vs credited*; endpoint scenarios report the
*evidence* of what leaked. Adding another is a single value in
`internal/scenario/catalog.go` — nothing else changes.

## Try it (no real payment system involved)

The repo ships `mockbank`, a deliberately-simple practice target that runs on
your own machine in three modes, so you can watch the bug appear and vanish.

```bash
# terminal 1 — the common bug: credits every delivery
go run ./cmd/mockbank -mode naive -addr 127.0.0.1:8099

# terminal 2 — test it
go run ./cmd/exactchange -target http://127.0.0.1:8099
#   → duplicate, race and replay FAIL; forged amount PASS (integrity holds)
```

Now the instructive part — a target that **dedupes, but not atomically**:

```bash
go run ./cmd/mockbank -mode racy -addr 127.0.0.1:8099
go run ./cmd/exactchange -target http://127.0.0.1:8099
#   → the simple duplicate test PASSES, but the concurrent race still FAILS.
#     "Looks fixed" is not fixed. Then try -mode fixed → exact change everywhere.
```

Add `-leaky` to make the target also spill internals on a bad request — what the
endpoint checks catch:

```bash
go run ./cmd/mockbank -mode fixed -leaky -addr 127.0.0.1:8099
go run ./cmd/exactchange -target http://127.0.0.1:8099
#   → money PASSES, but both endpoint checks FAIL and print the leaked evidence
#     (the signing secret in a stack trace; a DB error from a crafted reference)
```

Export a report instead of printing:

```bash
go run ./cmd/exactchange -target http://127.0.0.1:8099 -format html > report.html
go run ./cmd/exactchange -target http://127.0.0.1:8099 -format markdown
```

## The dashboard

```bash
go run ./cmd/exactchange-server      # http://127.0.0.1:7070
```

A local web app: type a target, run the tests, and watch the **money created out
of nothing** counter animate up. Each scenario shows paid-in vs credited with its
verdict; failures explain why and how to fix. Past runs are kept in history and
every report exports to HTML, Markdown or JSON. Point it only at systems you own.

Point `exactchange` (or the dashboard) at any endpoint you own with `-target` and
`-secret`. **Only test systems you own or are authorised to test.**

## Mobile companion (Android)

[`android/`](android/) is a Jetpack Compose app that demonstrates **hardware-backed
approval** of a run: it generates a non-exportable EC P-256 key in the Android
Keystore (StrongBox when available, else the TEE) and signs an approval token a
server can verify without the private key ever leaving the phone. See
[android/README.md](android/README.md) for the security model and the server
pairing design. Build: `cd android && ./gradlew :app:assembleDebug`.

## How it's built

```
cmd/exactchange         the tester CLI (plain-English report, CI exit code)
cmd/exactchange-server  the dashboard (API + embedded web, SQLite history)
cmd/mockbank            the local practice target (naive | racy | fixed)
internal/money          amounts as integer kobo — never floats
internal/mockbank       the webhook receiver + wallet, where the bug lives or not
internal/scenario       the HTTP client, the Scenario type, the catalog, RunAll
internal/report         one result DTO → text / markdown / html / json
internal/store          a Store interface + a SQLite implementation
internal/api + web      the dashboard's HTTP layer and embedded single-page UI
```

The CLI and the web app share the same `scenario.RunAll` and the same renderers,
so they can never disagree about what a test does. See **[docs/DESIGN.md](docs/DESIGN.md)**
for the decisions and tradeoffs, and **[docs/PRESENTATION.md](docs/PRESENTATION.md)**
for a 2-minute demo script.

Design choices that keep it modular, reliable and safe:

- **Money is never a float.** Every amount is an `int64` count of kobo.
- **Black-box by design.** The tester talks only HTTP and signs exactly like a
  real provider (HMAC-SHA512, as Paystack does), so a scenario runs unchanged
  against a real staging endpoint.
- **Signatures verified** in constant time; a forged body credits nothing (tested).
- **The signing secret is never stored** — used in memory for the run, then dropped.
- **Loopback only, test keys only.** The CLI carries no real credentials; the
  dashboard binds `127.0.0.1`.
- **Zero third-party dependencies in the CLI;** the SQLite driver is pure Go.

## Develop

```bash
go test ./...      # unit + in-process integration tests at every layer
go vet ./...
go build ./...
```

CI runs `go vet`, `go test -race`, `go build`, and then a job that **proves the
tool catches the bug**: it must fail the vulnerable targets and pass the fixed one.

## Docs

- [docs/DESIGN.md](docs/DESIGN.md) — architecture and tradeoffs
- [docs/PRESENTATION.md](docs/PRESENTATION.md) — the 2-minute demo and talking points
- [docs/sample-finding.md](docs/sample-finding.md) — a finding written as a report
- [docs/DISCLOSURE-TEMPLATE.md](docs/DISCLOSURE-TEMPLATE.md) — for real, authorised findings

> Intentionally-vulnerable practice target included for education. Do not deploy
> `mockbank`, and do not point the tester at anything you don't own.
