package scenario

import (
	"regexp"
	"strings"

	"github.com/theGoodB0rg/exactchange/internal/money"
)

// Catalog is the ordered list of scenarios ExactChange runs: the money-invariant
// checks first (the headline), then the endpoint-hygiene checks. Adding another
// is a single value here — nothing else in the codebase changes.
func Catalog() []Scenario {
	return []Scenario{
		DuplicateDelivery,
		ConcurrentDelivery,
		StaleReplay,
		ForgedAmount,
		LeakyErrors,
		ReferenceInjection,
	}
}

// amount used across money scenarios: ₦500.00, a believable small test payment.
var amount = money.Naira(500)

// ---- Money: the balance must come out right ----

// DuplicateDelivery — the single most common real-world payment bug. A payment
// succeeds once, but the success notification is delivered more than once,
// because providers retry when they don't get a quick 200.
var DuplicateDelivery = Scenario{
	Group: GroupMoney,
	Name:  "Paid once, but the confirmation arrived twice",
	Plain: "A customer pays once. The payment provider then delivers the\n" +
		"  success notification two times — real providers retry delivery\n" +
		"  until they get an acknowledgement.",
	Expect:  "credit the payment exactly once",
	WhyFail: "the handler credits on every delivery; it never records the\n       payment reference, so the second copy looks like a new payment",
	Fix:     "record the reference and credit in ONE atomic step — a unique\n       constraint on the reference, or check-and-credit inside a single DB\n       transaction (SELECT ... FOR UPDATE)",
	Run: func(c *Client, account string) (Outcome, error) {
		ref := NewRef()
		if _, err := c.SendWebhook(ref, amount, account); err != nil {
			return Outcome{}, err
		}
		if _, err := c.SendWebhook(ref, amount, account); err != nil {
			return Outcome{}, err
		}
		credited, err := c.Balance(account)
		return Money(amount, credited, amount), err
	},
}

// ConcurrentDelivery — the race-condition version, and the one that catches
// code which *thinks* it is safe. The same signed confirmation is delivered many
// times at the same instant.
var ConcurrentDelivery = Scenario{
	Group: GroupMoney,
	Name:  "Two confirmations raced each other",
	Plain: "The same signed confirmation is delivered 20 times at the exact\n" +
		"  same moment. Code that checks \"seen this before?\" and then credits\n" +
		"  in two separate steps can let several copies slip through together.",
	Expect:  "credit the payment exactly once, even under a burst",
	WhyFail: "check-then-credit is not atomic: concurrent copies all read\n       \"not yet processed\" before any of them has written the record",
	Fix:     "make the check and the credit one atomic operation — a unique\n       constraint on the reference, or a row lock held across both — so the\n       database, not the application, serialises the duplicates",
	Run: func(c *Client, account string) (Outcome, error) {
		ref := NewRef()
		if err := c.Burst(20, ref, amount, account); err != nil {
			return Outcome{}, err
		}
		credited, err := c.Balance(account)
		return Money(amount, credited, amount), err
	},
}

// StaleReplay — the attacker angle on the same weakness. A valid, settled
// payment's signed confirmation is captured and replayed later by hand.
var StaleReplay = Scenario{
	Group: GroupMoney,
	Name:  "An old receipt was replayed later",
	Plain: "An attacker captures the signed confirmation of one real ₦500\n" +
		"  payment and sends that exact copy again later. The signature still\n" +
		"  checks out — it only proves the body was not altered.",
	Expect:  "ignore the replay; the account was already credited once",
	WhyFail: "with no record of the reference, a replayed confirmation is\n       indistinguishable from a brand-new payment and pays out again",
	Fix:     "idempotency by reference defeats replay for free; a signed body\n       is authentic but not unique, so uniqueness must be enforced on the\n       reference (optionally add a timestamp + short tolerance to the signature)",
	Run: func(c *Client, account string) (Outcome, error) {
		ref := NewRef()
		if _, err := c.SendWebhook(ref, amount, account); err != nil {
			return Outcome{}, err
		}
		if _, err := c.Balance(account); err != nil { // time passes; a later check
			return Outcome{}, err
		}
		if _, err := c.SendWebhook(ref, amount, account); err != nil { // attacker replays
			return Outcome{}, err
		}
		credited, err := c.Balance(account)
		return Money(amount, credited, amount), err
	},
}

// ForgedAmount — an integrity check, and a demonstration of what a PASS looks
// like. An attacker edits the amount on a genuine confirmation without the
// signing secret; a correct receiver rejects it and credits nothing.
var ForgedAmount = Scenario{
	Group: GroupMoney,
	Name:  "Someone inflated the amount on a real receipt",
	Plain: "An attacker takes a genuine ₦500 confirmation and edits the amount\n" +
		"  to ₦5,000,000 before sending it, without the signing secret.",
	Expect:  "reject the tampered confirmation and credit nothing",
	WhyFail: "the body is credited without checking that the signature still\n       matches it — so any amount the attacker types is honoured",
	Fix:     "verify the HMAC signature over the raw body on every webhook, with\n       a constant-time comparison, before reading a single field from it",
	Run: func(c *Client, account string) (Outcome, error) {
		ref := NewRef()
		genuine := c.Event(ref, amount, account)
		sig := c.Sign(genuine)
		forged := c.Event(ref, money.Naira(5_000_000), account)
		if _, err := c.SendRaw(forged, sig); err != nil {
			return Outcome{}, err
		}
		credited, err := c.Balance(account)
		return Money(0, credited, 0), err
	},
}

// ---- Endpoint: what the webhook says back must not help an attacker ----

// LeakyErrors — a chatty error handler. A payment endpoint that answers a bad
// request with a stack trace, a config dump, or (worst) its signing secret hands
// an attacker the internals they need. We send a request that fails and read
// what comes back.
var LeakyErrors = Scenario{
	Group: GroupEndpoint,
	Name:  "The error message told me too much",
	Plain: "A request is sent with a bad signature so it fails. A careful\n" +
		"  endpoint replies with a short, generic error; a chatty one spills a\n" +
		"  stack trace, internal file paths, or secrets.",
	Expect:  "reply with a short, generic error and no internals",
	WhyFail: "the error path returns debug detail to the caller — stack traces,\n       file paths or secret material an attacker can use",
	Fix:     "return a generic message and a request id; log the detail server-\n       side only. Never echo exceptions, queries or secrets to the client",
	Run: func(c *Client, account string) (Outcome, error) {
		body := c.Event(NewRef(), amount, account)
		_, resp, err := c.SendProbe(body, "deadbeef") // deliberately wrong signature
		if err != nil {
			return Outcome{}, err
		}
		if hit := detectLeak(c.Secret, resp); hit != "" {
			return Signal(false, hit), nil
		}
		return Signal(true, ""), nil
	},
}

// ReferenceInjection — a focused, payment-specific injection probe (not a general
// SQLi scanner). A crafted payment reference is sent in a validly-signed webhook;
// if it reaches a query and the endpoint leaks a database error, that is
// error-based SQL injection on the money path.
var ReferenceInjection = Scenario{
	Group: GroupEndpoint,
	Name:  "A crafted reference reached the database",
	Plain: "A validly-signed confirmation is sent whose payment reference\n" +
		"  contains a SQL metacharacter. If the endpoint answers with a database\n" +
		"  error, the reference reached a query unsafely.",
	Expect:  "treat the reference as opaque data and never surface a DB error",
	WhyFail: "the reference is concatenated into SQL; a quote breaks the query\n       and the driver's error is returned to the caller (error-based SQLi)",
	Fix:     "use parameterised queries / prepared statements for every value;\n       never build SQL by string concatenation, and never return DB errors",
	Run: func(c *Client, account string) (Outcome, error) {
		probe := "REF-x' OR '1'='1"
		body := c.Event(probe, amount, account)
		_, resp, err := c.SendProbe(body, c.Sign(body)) // valid signature
		if err != nil {
			return Outcome{}, err
		}
		if hit := detectSQLError(resp); hit != "" {
			return Signal(false, hit), nil
		}
		return Signal(true, ""), nil
	},
}

// ---- leak detection ----

var (
	stackOrPathRe = regexp.MustCompile(`(?i)(goroutine \d+|panic:|\bat .+\.go:\d+|[A-Za-z]:\\[\w\\/.]+\.go|/(?:home|users|root|app)/[\w/.]+\.go)`)
	sqlErrorRe    = regexp.MustCompile(`(?i)(syntax error at or near|unterminated quoted string|\bpq:|\bsqlite3?\b.*error|SQLSTATE|near "'"|unexpected token|SQL (?:syntax|error))`)
)

// detectLeak returns a short description of the first sensitive thing found in a
// response body: the signing secret itself, a stack trace / internal path, or a
// database error. Empty means nothing sensitive leaked.
func detectLeak(secret, body string) string {
	// Only match a secret long enough to be one — a 1–2 char value is a
	// substring of ordinary error text and would false-positive.
	if len(secret) >= 8 && strings.Contains(body, secret) {
		return "response contained the signing secret"
	}
	if m := stackOrPathRe.FindString(body); m != "" {
		return "response leaked internals: " + snippet(m)
	}
	return detectSQLError(body)
}

// detectSQLError returns a description if the body looks like a surfaced database
// error, else empty.
func detectSQLError(body string) string {
	if m := sqlErrorRe.FindString(body); m != "" {
		return "response leaked a database error: " + snippet(m)
	}
	return ""
}

func snippet(s string) string {
	s = strings.TrimSpace(s)
	if len(s) > 80 {
		s = s[:80] + "…"
	}
	return s
}
