package store

import (
	"context"
	"database/sql"
	"fmt"

	_ "modernc.org/sqlite" // pure-Go SQLite driver (no cgo, builds anywhere)

	"github.com/theGoodB0rg/exactchange/internal/money"
	"github.com/theGoodB0rg/exactchange/internal/report"
)

// SQLite is a Store backed by a single SQLite file (or :memory:).
type SQLite struct{ db *sql.DB }

// OpenSQLite opens (and creates/migrates) a SQLite store at path. Use
// ":memory:" for an ephemeral store in tests. WAL + a busy timeout keep
// concurrent dashboard writes reliable.
func OpenSQLite(path string) (*SQLite, error) {
	dsn := "file:" + path + "?_pragma=busy_timeout(5000)&_pragma=foreign_keys(1)"
	if path != ":memory:" {
		dsn += "&_pragma=journal_mode(WAL)"
	}
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, err
	}
	// SQLite tolerates one writer; keep the pool small and predictable.
	db.SetMaxOpenConns(1)
	if _, err := db.Exec(schema); err != nil {
		db.Close()
		return nil, fmt.Errorf("migrate: %w", err)
	}
	return &SQLite{db: db}, nil
}

func (s *SQLite) Close() error { return s.db.Close() }

// Save writes the run and all its findings in one transaction, so a reader
// never sees a half-stored run.
func (s *SQLite) Save(ctx context.Context, run report.Run) (string, error) {
	id := newID()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return "", err
	}
	defer tx.Rollback() // no-op after a successful Commit

	_, err = tx.ExecContext(ctx,
		`INSERT INTO runs(id,target,tool,version,started_at,total,passed,failed)
		 VALUES(?,?,?,?,?,?,?,?)`,
		id, run.Target, run.Tool, run.Version, run.StartedAt.UTC(),
		run.Total, run.Passed, run.Failed)
	if err != nil {
		return "", fmt.Errorf("insert run: %w", err)
	}

	stmt, err := tx.PrepareContext(ctx,
		`INSERT INTO findings(run_id,ord,grp,name,plain,expect,pass,has_money,
		   paid_in_kobo,credited_kobo,expected_kobo,leak_kobo,evidence,why,fix,error)
		 VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`)
	if err != nil {
		return "", err
	}
	defer stmt.Close()

	for i, f := range run.Findings {
		if _, err = stmt.ExecContext(ctx,
			id, i, f.Group, f.Name, f.Plain, f.Expect, boolToInt(f.Pass), boolToInt(f.HasMoney),
			f.PaidIn, f.Credited, f.Expected, f.Leak,
			nullable(f.Evidence), nullable(f.Why), nullable(f.Fix), nullable(f.Error)); err != nil {
			return "", fmt.Errorf("insert finding %d: %w", i, err)
		}
	}
	if err = tx.Commit(); err != nil {
		return "", err
	}
	return id, nil
}

func (s *SQLite) Get(ctx context.Context, id string) (StoredRun, error) {
	var out StoredRun
	out.ID = id
	row := s.db.QueryRowContext(ctx,
		`SELECT target,tool,version,started_at,total,passed,failed
		 FROM runs WHERE id=?`, id)
	if err := row.Scan(&out.Target, &out.Tool, &out.Version,
		&out.StartedAt, &out.Total, &out.Passed, &out.Failed); err != nil {
		if err == sql.ErrNoRows {
			return out, ErrNotFound
		}
		return out, err
	}

	rows, err := s.db.QueryContext(ctx,
		`SELECT grp,name,plain,expect,pass,has_money,paid_in_kobo,credited_kobo,
		        expected_kobo,leak_kobo,evidence,why,fix,error
		 FROM findings WHERE run_id=? ORDER BY ord`, id)
	if err != nil {
		return out, err
	}
	defer rows.Close()
	for rows.Next() {
		var f report.Finding
		var pass, hasMoney int
		var evidence, why, fix, errStr sql.NullString
		if err := rows.Scan(&f.Group, &f.Name, &f.Plain, &f.Expect, &pass, &hasMoney,
			&f.PaidIn, &f.Credited, &f.Expected, &f.Leak,
			&evidence, &why, &fix, &errStr); err != nil {
			return out, err
		}
		f.Pass = pass != 0
		f.HasMoney = hasMoney != 0
		f.Evidence, f.Why, f.Fix, f.Error = evidence.String, why.String, fix.String, errStr.String
		f.PaidInStr = money.Kobo(f.PaidIn).String()
		f.CreditedStr = money.Kobo(f.Credited).String()
		f.LeakStr = money.Kobo(f.Leak).String()
		out.Findings = append(out.Findings, f)
	}
	return out, rows.Err()
}

func (s *SQLite) List(ctx context.Context, limit int) ([]Summary, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	rows, err := s.db.QueryContext(ctx,
		`SELECT id,target,started_at,total,passed,failed
		 FROM runs ORDER BY started_at DESC LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Summary
	for rows.Next() {
		var sm Summary
		if err := rows.Scan(&sm.ID, &sm.Target, &sm.StartedAt,
			&sm.Total, &sm.Passed, &sm.Failed); err != nil {
			return nil, err
		}
		out = append(out, sm)
	}
	return out, rows.Err()
}

// helpers

func boolToInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

func nullable(s string) any {
	if s == "" {
		return nil
	}
	return s
}
