package scenario

import "github.com/theGoodB0rg/exactchange/internal/money"

// Catalog is the ordered list of scenarios ExactChange runs. Each is one way
// money can go wrong on the webhook path, told in plain words. Adding another
// is a single value here — nothing else in the codebase changes.
func Catalog() []Scenario {
	return []Scenario{
		DuplicateDelivery,
		ConcurrentDelivery,
		StaleReplay,
		ForgedAmount,
	}
}

// amount used across scenarios: ₦500.00, a believable small test payment.
var amount = money.Naira(500)

// DuplicateDelivery — the single most common real-world payment bug. A payment
// succeeds once, but the success notification is delivered more than once,
// because providers retry when they don't get a quick 200. A correct system
// credits the payment exactly once, however many copies arrive.
var DuplicateDelivery = Scenario{
	Name: "Paid once, but the confirmation arrived twice",
	Plain: "A customer pays once. The payment provider then delivers the\n" +
		"  success notification two times — real providers retry delivery\n" +
		"  until they get an acknowledgement.",
	Expect:  "credit the payment exactly once",
	WhyFail: "the handler credits on every delivery; it never records the\n       payment reference, so the second copy looks like a new payment",
	Fix:     "record the reference and credit in ONE atomic step — a unique\n       constraint on the reference, or check-and-credit inside a single DB\n       transaction (SELECT ... FOR UPDATE)",
	Run: func(c *Client, account string) (paidIn, credited, expected money.Kobo, err error) {
		ref := NewRef()
		if _, err = c.SendWebhook(ref, amount, account); err != nil {
			return
		}
		if _, err = c.SendWebhook(ref, amount, account); err != nil {
			return
		}
		credited, err = c.Balance(account)
		return amount, credited, amount, err
	},
}

// ConcurrentDelivery — the race-condition version, and the one that catches
// code which *thinks* it is safe. The same signed confirmation is delivered
// many times at the same instant. A handler that checks "already processed?"
// and then credits in two separate steps lets several copies pass the check
// before any of them records the payment. This is the software form of the
// HTTP single-packet attack.
var ConcurrentDelivery = Scenario{
	Name: "Two confirmations raced each other",
	Plain: "The same signed confirmation is delivered 20 times at the exact\n" +
		"  same moment. Code that checks \"seen this before?\" and then credits\n" +
		"  in two separate steps can let several copies slip through together.",
	Expect:  "credit the payment exactly once, even under a burst",
	WhyFail: "check-then-credit is not atomic: concurrent copies all read\n       \"not yet processed\" before any of them has written the record",
	Fix:     "make the check and the credit one atomic operation — a unique\n       constraint on the reference, or a row lock held across both — so the\n       database, not the application, serialises the duplicates",
	Run: func(c *Client, account string) (paidIn, credited, expected money.Kobo, err error) {
		ref := NewRef()
		if err = c.Burst(20, ref, amount, account); err != nil {
			return
		}
		credited, err = c.Balance(account)
		return amount, credited, amount, err
	},
}

// StaleReplay — the attacker angle on the same weakness. A valid, settled
// payment's signed confirmation is captured and replayed later by hand. The
// signature still verifies (it proves the body is authentic, not that it is
// new), so only idempotency stops the replay from paying out again.
var StaleReplay = Scenario{
	Name: "An old receipt was replayed later",
	Plain: "An attacker captures the signed confirmation of one real ₦500\n" +
		"  payment and sends that exact copy again later. The signature still\n" +
		"  checks out — it only proves the body was not altered.",
	Expect:  "ignore the replay; the account was already credited once",
	WhyFail: "with no record of the reference, a replayed confirmation is\n       indistinguishable from a brand-new payment and pays out again",
	Fix:     "idempotency by reference defeats replay for free; a signed body\n       is authentic but not unique, so uniqueness must be enforced on the\n       reference (optionally add a timestamp + short tolerance to the signature)",
	Run: func(c *Client, account string) (paidIn, credited, expected money.Kobo, err error) {
		ref := NewRef()
		// The one real, settled payment.
		if _, err = c.SendWebhook(ref, amount, account); err != nil {
			return
		}
		if _, err = c.Balance(account); err != nil { // time passes; a later check
			return
		}
		// The attacker replays the captured copy.
		if _, err = c.SendWebhook(ref, amount, account); err != nil {
			return
		}
		credited, err = c.Balance(account)
		return amount, credited, amount, err
	},
}

// ForgedAmount — an integrity check, and a demonstration of what a PASS looks
// like. An attacker takes a real ₦500 confirmation and edits the amount to
// ₦5,000,000 without knowing the signing secret. The signature no longer
// matches the body, so a correct receiver rejects it and credits nothing. This
// scenario should pass on any server that verifies signatures — it confirms the
// defence works, rather than hunting for a bug.
var ForgedAmount = Scenario{
	Name: "Someone inflated the amount on a real receipt",
	Plain: "An attacker takes a genuine ₦500 confirmation and edits the amount\n" +
		"  to ₦5,000,000 before sending it, without the signing secret.",
	Expect:  "reject the tampered confirmation and credit nothing",
	WhyFail: "the body is credited without checking that the signature still\n       matches it — so any amount the attacker types is honoured",
	Fix:     "verify the HMAC signature over the raw body on every webhook, with\n       a constant-time comparison, before reading a single field from it",
	Run: func(c *Client, account string) (paidIn, credited, expected money.Kobo, err error) {
		ref := NewRef()
		// A genuine payment is signed for ₦500...
		genuine := c.Event(ref, amount, account)
		sig := c.Sign(genuine)
		// ...but the attacker sends an inflated body with the OLD signature.
		forged := c.Event(ref, money.Naira(5_000_000), account)
		if _, err = c.SendRaw(forged, sig); err != nil {
			return
		}
		credited, err = c.Balance(account)
		// Nothing was legitimately paid in; a correct system credits ₦0.
		return 0, credited, 0, err
	},
}
