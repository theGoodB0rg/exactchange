package scenario

import "github.com/theGoodB0rg/exactchange/internal/money"

// Group sorts scenarios into the two things ExactChange checks.
type Group string

const (
	// GroupMoney: the balance invariant — paid in must equal credited.
	GroupMoney Group = "money"
	// GroupEndpoint: the webhook endpoint's own hygiene — does it leak secrets
	// or internals, does a crafted field reach a query. No money changes hands.
	GroupEndpoint Group = "endpoint"
)

// Outcome is what a scenario observed. Money scenarios fill the amounts; endpoint
// scenarios fill Evidence. Pass is the single verdict either way.
type Outcome struct {
	HasMoney bool
	PaidIn   money.Kobo
	Credited money.Kobo
	Expected money.Kobo
	Pass     bool
	Evidence string // shown on failure for endpoint scenarios (what leaked)
}

// Money builds the outcome of a balance scenario: it passes when the system
// credited exactly what it should have.
func Money(paidIn, credited, expected money.Kobo) Outcome {
	return Outcome{
		HasMoney: true,
		PaidIn:   paidIn,
		Credited: credited,
		Expected: expected,
		Pass:     credited == expected,
	}
}

// Signal builds the outcome of an endpoint scenario: it passes when nothing bad
// was observed; on failure, evidence says what leaked or triggered.
func Signal(pass bool, evidence string) Outcome {
	return Outcome{HasMoney: false, Pass: pass, Evidence: evidence}
}

// Scenario is one way money or the endpoint can go wrong, told in plain words.
type Scenario struct {
	Group   Group
	Name    string // human name
	Plain   string // what happens, anyone can follow
	Expect  string // what a correct system should do
	WhyFail string // root cause, shown only on failure
	Fix     string // remediation, shown only on failure

	// Run performs the scenario against account and reports what it observed.
	Run func(c *Client, account string) (Outcome, error)
}

// Result is the outcome of running a Scenario.
type Result struct {
	Scenario Scenario
	Account  string
	Outcome  Outcome
	Err      error
}

// Pass is true when the scenario's expectation held.
func (r Result) Pass() bool { return r.Err == nil && r.Outcome.Pass }

// Leak is the money created out of nothing (money scenarios only).
func (r Result) Leak() money.Kobo { return r.Outcome.Credited - r.Outcome.Expected }

// Run executes a scenario and packages the result.
func Run(c *Client, s Scenario, account string) Result {
	out, err := s.Run(c, account)
	return Result{Scenario: s, Account: account, Outcome: out, Err: err}
}
