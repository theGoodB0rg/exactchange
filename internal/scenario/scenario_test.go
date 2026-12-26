package scenario_test

import (
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/theGoodB0rg/exactchange/internal/mockbank"
	"github.com/theGoodB0rg/exactchange/internal/scenario"
)

const secret = "test-secret"

// target spins up an in-process mockbank and returns a client pointed at it.
func target(t *testing.T, mode mockbank.Mode, leaky bool) *scenario.Client {
	t.Helper()
	srv := httptest.NewServer(mockbank.New(mode, secret).SetLeaky(leaky).Routes())
	t.Cleanup(srv.Close)
	return scenario.NewClient(srv.URL, secret)
}

func run(t *testing.T, c *scenario.Client, s scenario.Scenario) scenario.Result {
	t.Helper()
	r := scenario.Run(c, s, scenario.NewAccount("t"))
	if r.Err != nil {
		t.Fatalf("%s: run error: %v", s.Name, r.Err)
	}
	return r
}

func TestDuplicateDelivery_NaiveLeaks(t *testing.T) {
	r := run(t, target(t, mockbank.ModeNaive, false), scenario.DuplicateDelivery)
	if r.Pass() {
		t.Fatal("naive mode should leak money, but the scenario passed")
	}
	if r.Leak() != r.Outcome.PaidIn {
		t.Errorf("leak = %s, want %s (one duplicate credit)", r.Leak(), r.Outcome.PaidIn)
	}
}

func TestDuplicateDelivery_FixedGivesExactChange(t *testing.T) {
	r := run(t, target(t, mockbank.ModeFixed, false), scenario.DuplicateDelivery)
	if !r.Pass() {
		t.Fatalf("fixed mode should pass, got credited=%s expected=%s",
			r.Outcome.Credited, r.Outcome.Expected)
	}
}

func TestConcurrentDelivery_RacyFails(t *testing.T) {
	r := run(t, target(t, mockbank.ModeRacy, false), scenario.ConcurrentDelivery)
	if r.Pass() {
		t.Fatal("racy mode should lose the concurrent race, but it passed")
	}
}

func TestConcurrentDelivery_FixedPasses(t *testing.T) {
	if !run(t, target(t, mockbank.ModeFixed, false), scenario.ConcurrentDelivery).Pass() {
		t.Fatal("fixed mode should survive the burst")
	}
}

func TestForgedAmount_AlwaysRejected(t *testing.T) {
	// Signature integrity is mode-independent: a forged amount must never credit.
	if !run(t, target(t, mockbank.ModeNaive, false), scenario.ForgedAmount).Pass() {
		t.Fatal("a forged amount must be rejected")
	}
}

func TestLeakyErrors(t *testing.T) {
	// A careful server discloses nothing...
	if !run(t, target(t, mockbank.ModeFixed, false), scenario.LeakyErrors).Pass() {
		t.Error("non-leaky server should pass the disclosure check")
	}
	// ...a chatty one leaks internals (and, here, the secret).
	r := run(t, target(t, mockbank.ModeFixed, true), scenario.LeakyErrors)
	if r.Pass() {
		t.Fatal("leaky server should fail the disclosure check")
	}
	if !strings.Contains(strings.ToLower(r.Outcome.Evidence), "secret") &&
		!strings.Contains(strings.ToLower(r.Outcome.Evidence), "internal") {
		t.Errorf("evidence should name what leaked, got %q", r.Outcome.Evidence)
	}
}

func TestReferenceInjection(t *testing.T) {
	if !run(t, target(t, mockbank.ModeFixed, false), scenario.ReferenceInjection).Pass() {
		t.Error("non-leaky server should not surface a DB error")
	}
	r := run(t, target(t, mockbank.ModeFixed, true), scenario.ReferenceInjection)
	if r.Pass() {
		t.Fatal("leaky server should surface a DB error for a crafted reference")
	}
}
