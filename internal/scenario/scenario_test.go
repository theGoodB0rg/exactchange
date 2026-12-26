package scenario_test

import (
	"net/http/httptest"
	"testing"

	"github.com/theGoodB0rg/exactchange/internal/mockbank"
	"github.com/theGoodB0rg/exactchange/internal/scenario"
)

const secret = "test-secret"

// target spins up an in-process mockbank in the given mode and returns a client
// pointed at it. No real network, no ports — the whole money path under test.
func target(t *testing.T, mode mockbank.Mode) *scenario.Client {
	t.Helper()
	srv := httptest.NewServer(mockbank.New(mode, secret).Routes())
	t.Cleanup(srv.Close)
	return scenario.NewClient(srv.URL, secret)
}

func TestDuplicateDelivery_NaiveLeaks(t *testing.T) {
	c := target(t, mockbank.ModeNaive)
	r := scenario.Run(c, scenario.DuplicateDelivery, scenario.NewAccount("t"))
	if r.Err != nil {
		t.Fatalf("run error: %v", r.Err)
	}
	if r.Pass() {
		t.Fatalf("naive mode should leak money, but the scenario passed")
	}
	if r.Leak() != r.PaidIn { // one extra full credit
		t.Errorf("leak = %s, want %s (one duplicate credit)", r.Leak(), r.PaidIn)
	}
}

func TestDuplicateDelivery_FixedGivesExactChange(t *testing.T) {
	c := target(t, mockbank.ModeFixed)
	r := scenario.Run(c, scenario.DuplicateDelivery, scenario.NewAccount("t"))
	if r.Err != nil {
		t.Fatalf("run error: %v", r.Err)
	}
	if !r.Pass() {
		t.Fatalf("fixed mode should give exact change, got credited=%s expected=%s",
			r.Credited, r.Expected)
	}
}

// A tampered body with the wrong signature must be rejected: no credit at all.
func TestForgedSignatureIsRejected(t *testing.T) {
	c := target(t, mockbank.ModeFixed)
	acct := scenario.NewAccount("t")
	status, err := c.SendRaw([]byte(`{"event":"charge.success","data":{"reference":"x","amount":50000,"account":"`+acct+`","status":"success"}}`), "deadbeef")
	if err != nil {
		t.Fatalf("send error: %v", err)
	}
	if status != 401 {
		t.Errorf("forged signature got status %d, want 401", status)
	}
	bal, _ := c.Balance(acct)
	if bal != 0 {
		t.Errorf("forged webhook credited %s, want ₦0.00", bal)
	}
}
