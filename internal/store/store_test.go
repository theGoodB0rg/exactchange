package store_test

import (
	"context"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/theGoodB0rg/exactchange/internal/mockbank"
	"github.com/theGoodB0rg/exactchange/internal/report"
	"github.com/theGoodB0rg/exactchange/internal/scenario"
	"github.com/theGoodB0rg/exactchange/internal/store"
)

// A full slice of the system: run the real scenarios against an in-process
// naive target, persist the report, read it back, and check it survived.
func TestSaveGetList(t *testing.T) {
	srv := httptest.NewServer(mockbank.New(mockbank.ModeNaive, "s3cr3t").Routes())
	defer srv.Close()

	client := scenario.NewClient(srv.URL, "s3cr3t")
	run := report.FromResults(srv.URL, time.Now(), scenario.RunAll(client))
	if run.Total != 6 {
		t.Fatalf("expected 6 scenarios, got %d", run.Total)
	}
	if run.Failed != 3 { // the three money leaks; forged rejected; endpoint clean (not leaky)
		t.Fatalf("naive non-leaky target should fail 3 scenarios, got %d", run.Failed)
	}

	st, err := store.OpenSQLite(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	ctx := context.Background()

	id, err := st.Save(ctx, run)
	if err != nil {
		t.Fatalf("save: %v", err)
	}

	got, err := st.Get(ctx, id)
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	if got.ID != id || got.Total != run.Total || got.Failed != run.Failed {
		t.Errorf("round-trip mismatch: %+v", got)
	}
	if len(got.Findings) != 6 {
		t.Fatalf("expected 6 findings back, got %d", len(got.Findings))
	}
	if got.Findings[0].PaidInStr == "" || got.Findings[0].CreditedStr == "" {
		t.Error("money strings not reconstructed on read")
	}

	list, err := st.List(ctx, 10)
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(list) != 1 || list[0].ID != id {
		t.Errorf("list = %+v, want one run with id %s", list, id)
	}
}

func TestGetMissing(t *testing.T) {
	st, _ := store.OpenSQLite(":memory:")
	defer st.Close()
	if _, err := st.Get(context.Background(), "nope"); err != store.ErrNotFound {
		t.Errorf("got %v, want ErrNotFound", err)
	}
}
