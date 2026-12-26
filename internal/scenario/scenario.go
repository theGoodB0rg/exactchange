package scenario

import "github.com/theGoodB0rg/exactchange/internal/money"

// Scenario is one way money can go wrong, told in plain words.
//
// The whole tool reduces to a single question: after we do this to your
// endpoint, does the balance equal what was actually paid in? Everything a
// viewer needs — paid in, credited, pass/fail — comes out of Run. The jargon
// (WhyFail, Fix) is there for the people who want it, shown only on a failure.
type Scenario struct {
	Name    string // human name: "Paid once, but the confirmation arrived twice"
	Plain   string // what happens, in one or two sentences anyone can follow
	Expect  string // what a correct system should do
	WhyFail string // the root cause, shown only when it fails
	Fix     string // the remediation, shown only when it fails

	// Run performs the scenario against account and reports the money.
	// It returns how much was genuinely paid in, how much the system credited,
	// and how much a correct system should have credited.
	Run func(c *Client, account string) (paidIn, credited, expected money.Kobo, err error)
}

// Result is the outcome of running a Scenario.
type Result struct {
	Scenario Scenario
	Account  string
	PaidIn   money.Kobo
	Credited money.Kobo
	Expected money.Kobo
	Err      error
}

// Pass is true when the system credited exactly what it should have.
func (r Result) Pass() bool { return r.Err == nil && r.Credited == r.Expected }

// Leak is the money created out of nothing (or destroyed, if negative).
func (r Result) Leak() money.Kobo { return r.Credited - r.Expected }

// Run executes a scenario and packages the result.
func Run(c *Client, s Scenario, account string) Result {
	paidIn, credited, expected, err := s.Run(c, account)
	return Result{
		Scenario: s,
		Account:  account,
		PaidIn:   paidIn,
		Credited: credited,
		Expected: expected,
		Err:      err,
	}
}
