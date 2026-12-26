package store

// schema is written in portable SQL: it uses only types and syntax that mean
// the same thing in SQLite and PostgreSQL, so the Postgres backend can reuse it
// almost verbatim (swap AUTOINCREMENT for a serial/identity column).
const schema = `
CREATE TABLE IF NOT EXISTS runs (
    id         TEXT PRIMARY KEY,
    target     TEXT    NOT NULL,
    tool       TEXT    NOT NULL,
    version    TEXT    NOT NULL,
    started_at TIMESTAMP NOT NULL,
    total      INTEGER NOT NULL,
    passed     INTEGER NOT NULL,
    failed     INTEGER NOT NULL
);

CREATE TABLE IF NOT EXISTS findings (
    id            INTEGER PRIMARY KEY AUTOINCREMENT,
    run_id        TEXT    NOT NULL REFERENCES runs(id) ON DELETE CASCADE,
    ord           INTEGER NOT NULL,
    grp           TEXT    NOT NULL,
    name          TEXT    NOT NULL,
    plain         TEXT    NOT NULL,
    expect        TEXT    NOT NULL,
    pass          INTEGER NOT NULL,
    has_money     INTEGER NOT NULL,
    paid_in_kobo  INTEGER NOT NULL,
    credited_kobo INTEGER NOT NULL,
    expected_kobo INTEGER NOT NULL,
    leak_kobo     INTEGER NOT NULL,
    evidence      TEXT,
    why           TEXT,
    fix           TEXT,
    error         TEXT
);

CREATE INDEX IF NOT EXISTS idx_findings_run ON findings(run_id, ord);
CREATE INDEX IF NOT EXISTS idx_runs_started ON runs(started_at DESC);
`
