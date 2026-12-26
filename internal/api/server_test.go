package api_test

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/theGoodB0rg/exactchange/internal/api"
	"github.com/theGoodB0rg/exactchange/internal/mockbank"
	"github.com/theGoodB0rg/exactchange/internal/store"
)

func newAPI(t *testing.T) (*httptest.Server, string) {
	t.Helper()
	// A naive practice target to point the API at.
	target := httptest.NewServer(mockbank.New(mockbank.ModeNaive, "s").Routes())
	t.Cleanup(target.Close)

	st, err := store.OpenSQLite(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })

	srv := api.New(st, http.NotFoundHandler())
	api := httptest.NewServer(srv.Handler())
	t.Cleanup(api.Close)
	return api, target.URL
}

func TestRunFlow(t *testing.T) {
	apiSrv, target := newAPI(t)

	// create a run
	body := `{"target":"` + target + `","secret":"s"}`
	resp, err := http.Post(apiSrv.URL+"/api/runs", "application/json", strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("POST /api/runs = %d, want 201", resp.StatusCode)
	}
	var created struct {
		ID     string `json:"id"`
		Failed int    `json:"failed"`
		Total  int    `json:"total"`
	}
	json.NewDecoder(resp.Body).Decode(&created)
	resp.Body.Close()
	if created.Total != 4 || created.Failed != 3 {
		t.Fatalf("naive target: total=%d failed=%d, want 4/3", created.Total, created.Failed)
	}

	// list
	if n := countRuns(t, apiSrv.URL); n != 1 {
		t.Errorf("history has %d runs, want 1", n)
	}

	// fetch one
	get(t, apiSrv.URL+"/api/runs/"+created.ID, http.StatusOK)

	// export every format
	for _, f := range []string{"html", "markdown", "json"} {
		get(t, apiSrv.URL+"/api/runs/"+created.ID+"/report?format="+f, http.StatusOK)
	}

	// unknown id and bad target
	get(t, apiSrv.URL+"/api/runs/deadbeef", http.StatusNotFound)
	bad, _ := http.Post(apiSrv.URL+"/api/runs", "application/json", strings.NewReader(`{"target":"ftp://x"}`))
	if bad.StatusCode != http.StatusBadRequest {
		t.Errorf("bad target = %d, want 400", bad.StatusCode)
	}
	bad.Body.Close()
}

func countRuns(t *testing.T, base string) int {
	t.Helper()
	b := get(t, base+"/api/runs", http.StatusOK)
	var runs []map[string]any
	json.Unmarshal(b, &runs)
	return len(runs)
}

func get(t *testing.T, url string, want int) []byte {
	t.Helper()
	resp, err := http.Get(url)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != want {
		t.Fatalf("GET %s = %d, want %d", url, resp.StatusCode, want)
	}
	b, _ := io.ReadAll(resp.Body)
	return b
}
