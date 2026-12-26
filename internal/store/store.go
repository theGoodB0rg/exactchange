// Package store persists test runs so the dashboard can show history and let
// you re-open a report later. It is defined as an interface with a SQLite
// implementation (the default, zero-setup and verified here); a Postgres
// implementation can drop in behind the same interface for a server deployment
// — the SQL schema in schema.go is written to port cleanly.
//
// Security note: the webhook signing secret is NEVER persisted. It is used only
// in memory for the duration of a run; only the results are stored.
package store

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"time"

	"github.com/theGoodB0rg/exactchange/internal/report"
)

// ErrNotFound is returned by Get when no run has the given id.
var ErrNotFound = errors.New("run not found")

// Summary is a run without its findings, for history lists.
type Summary struct {
	ID        string    `json:"id"`
	Target    string    `json:"target"`
	StartedAt time.Time `json:"started_at"`
	Total     int       `json:"total"`
	Passed    int       `json:"passed"`
	Failed    int       `json:"failed"`
}

// Store persists and retrieves runs.
type Store interface {
	// Save stores a run and returns the id assigned to it.
	Save(ctx context.Context, run report.Run) (string, error)
	// Get returns a stored run by id, with its findings.
	Get(ctx context.Context, id string) (StoredRun, error)
	// List returns the most recent runs, newest first, up to limit.
	List(ctx context.Context, limit int) ([]Summary, error)
	// Close releases resources.
	Close() error
}

// StoredRun is a run read back from storage: its id plus the report.
type StoredRun struct {
	ID string `json:"id"`
	report.Run
}

// newID returns a short, URL-safe, collision-resistant run id.
func newID() string {
	var b [8]byte
	_, _ = rand.Read(b[:])
	return hex.EncodeToString(b[:])
}
