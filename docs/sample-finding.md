# Sample finding — Broken Object Idempotency on the payment webhook (double credit)

> **This is a worked example** written against the bundled practice target
> (`cmd/mockbank -mode racy`), to show how ExactChange output becomes a finding
> report. It names no real system. Use `docs/DISCLOSURE-TEMPLATE.md` when
> reporting a real issue in a system you are authorised to test.

| | |
|---|---|
| **Title** | Concurrent webhook delivery double-credits a wallet (broken idempotency) |
| **Severity** | High |
| **CVSS 3.1** | 8.2 — `AV:N/AC:H/PR:L/UI:N/S:U/C:N/I:H/A:H` |
| **CWE** | CWE-367 (TOCTOU race), CWE-837 (reliance on a single, non-atomic check) |
| **Class** | OWASP API Top 10 — API6:2023 Unrestricted Access to Business Flows |
| **Status** | Reproduced |

## Summary

The payment-success webhook handler is **not idempotent under concurrency**. It
checks whether a payment reference has already been processed and then credits
the wallet in two separate steps. When the same signed confirmation is delivered
several times simultaneously — which payment providers do on retry, and which an
attacker can force by replaying one captured copy in parallel — multiple
deliveries pass the "already processed?" check before any of them records the
payment. Each then credits the wallet, so one payment pays out many times.

## Affected endpoint

`POST /webhook` (payment-success handler), wallet-credit path.

## Pre-conditions

- The ability to cause one genuine payment (any amount), and to capture its
  signed webhook — or to be a provider whose retries race.
- No special privileges beyond making a payment.

## Steps to reproduce

1. Make one real payment of ₦500 and capture the signed `charge.success`
   webhook body and its signature.
2. Deliver that exact, unmodified request 20 times concurrently (ExactChange
   `Burst`, or Turbo Intruder's single-packet attack).
3. Read the crediting account's balance.

With ExactChange:

```
$ exactchange -target https://staging.example/webhook -secret <staging-secret>
▶ Two confirmations raced each other
  Paid in:   ₦500.00
  Credited:  ₦10,000.00   ✗
  Leak:      ₦9,500.00 created out of nothing
  VERDICT: FAIL — the balance does not match what was paid.
```

## Impact

Direct, attacker-controlled creation of account value from a single real
payment. At 20× per burst and repeatable, a ₦500 payment becomes arbitrary
balance. This is a direct financial-loss and fraud vector; the same weakness
settles duplicate payouts, gift-card credits, and referral bonuses.

Real precedent for the class: FOSSBilling patched a race that let authenticated
users double-spend client credits (fixed by explicit locking); public reporting
describes the same non-idempotent-webhook pattern on live payment gateways.

## Evidence

- One payment in: `₦500.00`. Balance after a 20× concurrent burst: `₦10,000.00`.
- All 20 deliveries returned `200 OK`; the signature was valid on every one
  (the body was never altered), confirming the defect is idempotency, not
  signature verification.
- Export: `exactchange -format html` / the dashboard's "Open report".

## Remediation

Make the check and the credit **one atomic operation** so the database, not the
application, serialises duplicates:

- Add a **unique constraint** on the payment reference in the credits/ledger
  table and treat a duplicate-key error as "already processed, do nothing"; or
- Hold a **row lock** across the check and the write — `SELECT ... FOR UPDATE`
  on the reference inside a single transaction, then credit; or
- Gate the credit on an **idempotency key** with `INSERT ... ON CONFLICT DO
  NOTHING`, crediting only when the insert created the row.

Secondary hardening: validate the webhook amount against the amount stored when
the reference was created; keep constant-time signature verification; consider a
timestamp + short tolerance on the signature to bound replay.

## Retest

Re-run the scenario against the fixed handler; the balance must read exactly
`₦500.00` after any number of concurrent deliveries (ExactChange: `VERDICT:
PASS`).

## References

- OWASP API Security Top 10 — API6:2023 Unrestricted Access to Business Flows
- OWASP WSTG — Testing for the Circumvention of Work Flows
- PortSwigger Research — "Smashing the state machine" / single-packet attack
- FOSSBilling advisory — double-spend of client credits via race condition
