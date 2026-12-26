// Package api is the HTTP layer behind the dashboard: it lists the scenarios,
// runs them against a target, stores the result, and serves past runs and their
// exports. It holds no business logic of its own — it calls the same
// scenario.RunAll and report renderers the CLI uses, so the web and the command
// line can never disagree about what a test does.
package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/theGoodB0rg/exactchange/internal/report"
	"github.com/theGoodB0rg/exactchange/internal/scenario"
	"github.com/theGoodB0rg/exactchange/internal/store"
)

// Server wires the store and the embedded dashboard into one HTTP handler.
type Server struct {
	store store.Store
	web   http.Handler
}

// New returns a Server. web is the dashboard file system (see package web).
func New(st store.Store, web http.Handler) *Server {
	return &Server{store: st, web: web}
}

// Handler builds the router. API routes take precedence over the static
// catch-all because they are more specific.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/scenarios", s.listScenarios)
	mux.HandleFunc("POST /api/runs", s.createRun)
	mux.HandleFunc("GET /api/runs", s.listRuns)
	mux.HandleFunc("GET /api/runs/{id}", s.getRun)
	mux.HandleFunc("GET /api/runs/{id}/report", s.exportRun)
	mux.Handle("/", s.web)
	return logging(mux)
}

// GET /api/scenarios — what the tool checks, in plain words.
func (s *Server) listScenarios(w http.ResponseWriter, r *http.Request) {
	type desc struct {
		Name   string `json:"name"`
		Plain  string `json:"plain"`
		Expect string `json:"expect"`
	}
	var out []desc
	for _, sc := range scenario.Catalog() {
		out = append(out, desc{sc.Name, sc.Plain, sc.Expect})
	}
	writeJSON(w, http.StatusOK, out)
}

// POST /api/runs {target, secret} — run every scenario, store it, return it.
func (s *Server) createRun(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Target string `json:"target"`
		Secret string `json:"secret"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&in); err != nil {
		httpError(w, http.StatusBadRequest, "invalid JSON body")
		return
	}
	in.Target = strings.TrimSpace(in.Target)
	if err := validTarget(in.Target); err != nil {
		httpError(w, http.StatusBadRequest, err.Error())
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 60*time.Second)
	defer cancel()

	client := scenario.NewClient(in.Target, in.Secret)
	started := time.Now()
	run := report.FromResults(in.Target, started, scenario.RunAll(client))

	// The secret is never stored — only the results are.
	id, err := s.store.Save(ctx, run)
	if err != nil {
		httpError(w, http.StatusInternalServerError, "could not store run")
		return
	}
	writeJSON(w, http.StatusCreated, store.StoredRun{ID: id, Run: run})
}

// GET /api/runs — recent run summaries.
func (s *Server) listRuns(w http.ResponseWriter, r *http.Request) {
	runs, err := s.store.List(r.Context(), 50)
	if err != nil {
		httpError(w, http.StatusInternalServerError, "could not list runs")
		return
	}
	if runs == nil {
		runs = []store.Summary{}
	}
	writeJSON(w, http.StatusOK, runs)
}

// GET /api/runs/{id} — a stored run with its findings.
func (s *Server) getRun(w http.ResponseWriter, r *http.Request) {
	run, err := s.load(r.Context(), w, r.PathValue("id"))
	if err != nil {
		return // load already wrote the error
	}
	writeJSON(w, http.StatusOK, run)
}

// GET /api/runs/{id}/report?format=html|markdown|json — a downloadable report.
func (s *Server) exportRun(w http.ResponseWriter, r *http.Request) {
	run, err := s.load(r.Context(), w, r.PathValue("id"))
	if err != nil {
		return
	}
	switch r.URL.Query().Get("format") {
	case "html", "":
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_ = report.HTML(w, run.Run)
	case "markdown", "md":
		w.Header().Set("Content-Type", "text/markdown; charset=utf-8")
		w.Header().Set("Content-Disposition", "attachment; filename=exactchange-"+run.ID+".md")
		report.Markdown(w, run.Run)
	case "json":
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Content-Disposition", "attachment; filename=exactchange-"+run.ID+".json")
		_ = report.JSON(w, run.Run)
	default:
		httpError(w, http.StatusBadRequest, "format must be html, markdown or json")
	}
}

func (s *Server) load(ctx context.Context, w http.ResponseWriter, id string) (store.StoredRun, error) {
	run, err := s.store.Get(ctx, id)
	if errors.Is(err, store.ErrNotFound) {
		httpError(w, http.StatusNotFound, "no run with that id")
		return run, err
	}
	if err != nil {
		httpError(w, http.StatusInternalServerError, "could not read run")
		return run, err
	}
	return run, nil
}

// validTarget keeps the tool pointed at real HTTP(S) endpoints and gives a
// clear message otherwise.
func validTarget(raw string) error {
	if raw == "" {
		return errors.New("target is required")
	}
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") {
		return errors.New("target must be an http(s) URL, e.g. http://127.0.0.1:8099")
	}
	return nil
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func httpError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}
