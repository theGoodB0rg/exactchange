# Responsible-disclosure template

Use this when ExactChange finds a real issue in a system you are **authorised**
to test (your own product, a client engagement, or a program whose scope and
rules of engagement permit it). Fill the brackets; keep it factual and calm.

> Before sending anything: confirm the target is in scope, that testing was
> authorised, and that you used **staging / test keys**, not production. Do not
> attach another party's secrets. One human should review this before it goes
> out.

---

**To:** [security@vendor] / [program intake]
**Subject:** Security report — non-idempotent payment webhook allows double credit

**Summary**
[One or two sentences: the webhook/credit path is not idempotent under
duplicate/concurrent delivery, allowing one payment to credit an account more
than once.]

**Severity:** [High] — direct creation of account value from a single payment.

**Affected:** [endpoint / feature], observed on [staging URL or environment],
[date/time, timezone].

**Reproduction (test environment, test keys)**
1. [Made one payment of X, captured the signed webhook.]
2. [Delivered the same signed confirmation N times concurrently.]
3. [Read the balance.]

**Result:** paid in [₦X], credited [₦Y], excess [₦Y−X] created from one payment.
All deliveries returned 200 and carried a valid signature (the body was
unchanged), so the issue is idempotency, not signature verification.

**Evidence:** [attach the ExactChange HTML/JSON report, request/response
captures]. Tooling: ExactChange (open source), authorised single-packet
delivery.

**Impact:** [attacker-controlled value creation / duplicate payouts / fraud].

**Suggested remediation:**
- Enforce idempotency atomically: unique constraint on the payment reference, or
  `SELECT ... FOR UPDATE` across check-and-credit, or `INSERT ... ON CONFLICT DO
  NOTHING` on an idempotency key.
- Validate the webhook amount against the stored amount for the reference.
- Keep constant-time signature verification; consider a timestamp + tolerance to
  bound replay.

**Disclosure:** I follow coordinated disclosure. I will not publish details until
a fix is released or [90] days have passed, whichever is first, and I'm happy to
retest. Contact: [name / handle / email].

---

### Checklist before sending
- [ ] Target is in scope and testing was authorised (written, if a client).
- [ ] Used staging/test keys; nothing touched production balances.
- [ ] No third party's secrets or personal data included in the report.
- [ ] A person reviewed this message.
- [ ] Sent to the official intake (security.txt / program page), not a random
      inbox.
