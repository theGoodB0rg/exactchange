// Package report turns scenario results into something people read: a coloured
// terminal summary, a Markdown or JSON artifact for CI, and a printable HTML
// report. Every format leads with the same money line — paid in vs credited —
// so the result is legible before any jargon.
package report

import (
	"time"

	"github.com/theGoodB0rg/exactchange/internal/money"
	"github.com/theGoodB0rg/exactchange/internal/scenario"
)

// Version is the tool version stamped on every report.
const Version = "0.1.0"

// Finding is one scenario's outcome, flattened so it serialises cleanly (no
// function values) and renders identically in every format.
type Finding struct {
	Group       string `json:"group"` // "money" | "endpoint"
	Name        string `json:"name"`
	Plain       string `json:"plain"`
	Expect      string `json:"expect"`
	Pass        bool   `json:"pass"`
	HasMoney    bool   `json:"has_money"`
	PaidIn      int64  `json:"paid_in_kobo"`
	Credited    int64  `json:"credited_kobo"`
	Expected    int64  `json:"expected_kobo"`
	Leak        int64  `json:"leak_kobo"`
	PaidInStr   string `json:"paid_in"`
	CreditedStr string `json:"credited"`
	LeakStr     string `json:"leak"`
	Evidence    string `json:"evidence,omitempty"`
	Why         string `json:"why,omitempty"`
	Fix         string `json:"fix,omitempty"`
	Error       string `json:"error,omitempty"`
}

// Run is a whole test run against one target.
type Run struct {
	Tool      string    `json:"tool"`
	Version   string    `json:"version"`
	Target    string    `json:"target"`
	StartedAt time.Time `json:"started_at"`
	Total     int       `json:"total"`
	Passed    int       `json:"passed"`
	Failed    int       `json:"failed"`
	Findings  []Finding `json:"findings"`
}

// OK reports whether every scenario passed.
func (r Run) OK() bool { return r.Failed == 0 }

// FromResults builds a Run from raw scenario results.
func FromResults(target string, started time.Time, results []scenario.Result) Run {
	run := Run{
		Tool:      "ExactChange",
		Version:   Version,
		Target:    target,
		StartedAt: started,
		Findings:  make([]Finding, 0, len(results)),
	}
	for _, r := range results {
		o := r.Outcome
		f := Finding{
			Group:       string(r.Scenario.Group),
			Name:        r.Scenario.Name,
			Plain:       r.Scenario.Plain,
			Expect:      r.Scenario.Expect,
			Pass:        r.Pass(),
			HasMoney:    o.HasMoney,
			PaidIn:      int64(o.PaidIn),
			Credited:    int64(o.Credited),
			Expected:    int64(o.Expected),
			Leak:        int64(r.Leak()),
			PaidInStr:   o.PaidIn.String(),
			CreditedStr: o.Credited.String(),
			LeakStr:     money.Kobo(r.Leak()).String(),
			Evidence:    o.Evidence,
		}
		if r.Err != nil {
			f.Error = r.Err.Error()
		}
		if !f.Pass {
			f.Why = r.Scenario.WhyFail
			f.Fix = r.Scenario.Fix
			run.Failed++
		} else {
			run.Passed++
		}
		run.Total++
		run.Findings = append(run.Findings, f)
	}
	return run
}
