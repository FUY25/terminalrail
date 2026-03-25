package session

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	_ "modernc.org/sqlite"

	"terminalrail/internal/app"
)

type AccessMode int

const (
	AccessReader AccessMode = iota
	AccessWriter
)

type Store struct {
	db  *sql.DB
	now func() time.Time
}

type Session struct {
	SessionID        string
	PID              int
	ProcessStartTime int64
	Tool             string
	Task             string
	ProjectPath      string
	ProjectName      string
	AutoStatus       Status
	AutoDetail       string
	AutoConfidence   Confidence
	Status           Status
	StatusDetail     string
	StatusConfidence Confidence
	WindowID         int
	IsPinned         bool
	IsArchived       bool
	Notes            string
	CreatedAt        time.Time
	LastActive       time.Time
	UpdatedAt        time.Time
	ManualStatus     Status
	ExitCode         *int
}

type ListOptions struct {
	IncludeArchived bool
}

func Open(paths app.Paths, mode AccessMode) (*Store, error) {
	if err := app.EnsurePaths(paths); err != nil {
		return nil, err
	}

	db, err := sql.Open("sqlite", paths.DBPath)
	if err != nil {
		return nil, fmt.Errorf("open sqlite database: %w", err)
	}

	switch mode {
	case AccessWriter:
		db.SetMaxOpenConns(1)
	case AccessReader:
		db.SetMaxOpenConns(0)
	}

	store := &Store{
		db:  db,
		now: time.Now,
	}

	if err := store.init(); err != nil {
		_ = db.Close()
		return nil, err
	}

	return store, nil
}

func (s *Store) Close() error {
	return s.db.Close()
}

func (s *Store) init() error {
	pragmas := []string{
		"PRAGMA journal_mode = WAL;",
		"PRAGMA busy_timeout = 5000;",
		"PRAGMA synchronous = NORMAL;",
		"PRAGMA foreign_keys = ON;",
	}

	for _, pragma := range pragmas {
		if _, err := s.db.Exec(pragma); err != nil {
			return fmt.Errorf("apply pragma %q: %w", pragma, err)
		}
	}

	schema := `
CREATE TABLE IF NOT EXISTS sessions (
	session_id TEXT PRIMARY KEY,
	pid INTEGER NOT NULL,
	process_start_time INTEGER NOT NULL DEFAULT 0,
	tool TEXT NOT NULL,
	task TEXT,
	project_path TEXT,
	project_name TEXT,
	auto_status TEXT NOT NULL DEFAULT 'running',
	auto_status_detail TEXT NOT NULL DEFAULT '',
	auto_status_confidence TEXT NOT NULL DEFAULT 'explicit',
	status TEXT NOT NULL DEFAULT 'running',
	status_detail TEXT NOT NULL DEFAULT '',
	status_confidence TEXT NOT NULL DEFAULT 'explicit',
	window_id INTEGER,
	is_pinned INTEGER NOT NULL DEFAULT 0,
	is_archived INTEGER NOT NULL DEFAULT 0,
	notes TEXT NOT NULL DEFAULT '',
	created_at TEXT NOT NULL,
	last_active TEXT NOT NULL,
	updated_at TEXT NOT NULL,
	manual_status TEXT,
	exit_code INTEGER
);

CREATE INDEX IF NOT EXISTS idx_sessions_active
ON sessions (is_archived, is_pinned, status, updated_at DESC);

CREATE INDEX IF NOT EXISTS idx_sessions_project
ON sessions (project_name, updated_at DESC);
`

	if _, err := s.db.Exec(schema); err != nil {
		return fmt.Errorf("migrate schema: %w", err)
	}

	return nil
}

func (s *Store) CreateSession(ctx context.Context, sess Session) error {
	if sess.SessionID == "" {
		return errors.New("session_id is required")
	}
	now := s.now().UTC()
	if sess.CreatedAt.IsZero() {
		sess.CreatedAt = now
	}
	if sess.LastActive.IsZero() {
		sess.LastActive = sess.CreatedAt
	}
	if sess.UpdatedAt.IsZero() {
		sess.UpdatedAt = sess.CreatedAt
	}
	if sess.ProjectName == "" && sess.ProjectPath != "" {
		sess.ProjectName = filepath.Base(sess.ProjectPath)
	}
	if sess.Status == "" {
		sess.Status = StatusRunning
	}
	if sess.StatusConfidence == "" {
		sess.StatusConfidence = ConfidenceExplicit
	}

	_, err := s.db.ExecContext(ctx, `
INSERT INTO sessions (
	session_id, pid, process_start_time, tool, task, project_path, project_name,
	auto_status, auto_status_detail, auto_status_confidence,
	status, status_detail, status_confidence, window_id, is_pinned, is_archived,
	notes, created_at, last_active, updated_at, manual_status, exit_code
) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
`,
		sess.SessionID,
		sess.PID,
		sess.ProcessStartTime,
		sess.Tool,
		sess.Task,
		sess.ProjectPath,
		sess.ProjectName,
		string(sess.Status),
		sess.StatusDetail,
		string(sess.StatusConfidence),
		string(sess.Status),
		sess.StatusDetail,
		string(sess.StatusConfidence),
		nullableInt(sess.WindowID),
		boolToInt(sess.IsPinned),
		boolToInt(sess.IsArchived),
		sess.Notes,
		timeToText(sess.CreatedAt),
		timeToText(sess.LastActive),
		timeToText(sess.UpdatedAt),
		nullableStatus(sess.ManualStatus),
		nullableExitCode(sess.ExitCode),
	)
	if err != nil {
		return fmt.Errorf("insert session: %w", err)
	}
	return nil
}

func (s *Store) ListSessions(ctx context.Context, opts ListOptions) ([]Session, error) {
	query := `
SELECT
	session_id, pid, process_start_time, tool, task, project_path, project_name,
	auto_status, auto_status_detail, auto_status_confidence,
	status, status_detail, status_confidence, window_id, is_pinned, is_archived,
	notes, created_at, last_active, updated_at, manual_status, exit_code
FROM sessions
`
	args := []any{}
	if !opts.IncludeArchived {
		query += " WHERE is_archived = 0"
	}
	query += " ORDER BY updated_at DESC"

	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("list sessions: %w", err)
	}
	defer rows.Close()

	var sessions []Session
	for rows.Next() {
		sess, err := scanSession(rows)
		if err != nil {
			return nil, err
		}
		sessions = append(sessions, sess)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate sessions: %w", err)
	}
	return sessions, nil
}

func (s *Store) GetSession(ctx context.Context, sessionID string) (Session, error) {
	row := s.db.QueryRowContext(ctx, `
SELECT
	session_id, pid, process_start_time, tool, task, project_path, project_name,
	auto_status, auto_status_detail, auto_status_confidence,
	status, status_detail, status_confidence, window_id, is_pinned, is_archived,
	notes, created_at, last_active, updated_at, manual_status, exit_code
FROM sessions
WHERE session_id = ?
`, sessionID)

	sess, err := scanSession(row)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return Session{}, fmt.Errorf("session %q not found: %w", sessionID, err)
		}
		return Session{}, err
	}
	return sess, nil
}

func (s *Store) ApplyDetection(ctx context.Context, sessionID string, detection Detection) error {
	now := s.now().UTC()
	_, err := s.db.ExecContext(ctx, `
UPDATE sessions
SET
	auto_status = ?,
	auto_status_detail = ?,
	auto_status_confidence = ?,
	status = CASE WHEN manual_status IS NULL THEN ? ELSE status END,
	status_detail = CASE WHEN manual_status IS NULL THEN ? ELSE status_detail END,
	status_confidence = CASE WHEN manual_status IS NULL THEN ? ELSE status_confidence END,
	last_active = ?,
	updated_at = ?
WHERE session_id = ?
`,
		string(detection.Status),
		detection.Detail,
		string(detection.Confidence),
		string(detection.Status),
		detection.Detail,
		string(detection.Confidence),
		timeToText(detection.LastActive),
		timeToText(now),
		sessionID,
	)
	if err != nil {
		return fmt.Errorf("apply detection: %w", err)
	}
	return nil
}

func (s *Store) RecordExit(ctx context.Context, sessionID string, exitCode int) error {
	status := StatusDone
	if exitCode != 0 {
		status = StatusError
	}
	now := s.now().UTC()

	_, err := s.db.ExecContext(ctx, `
UPDATE sessions
SET
	auto_status = ?,
	auto_status_detail = ?,
	auto_status_confidence = ?,
	manual_status = NULL,
	status = ?,
	status_detail = ?,
	status_confidence = ?,
	exit_code = ?,
	updated_at = ?
WHERE session_id = ?
`,
		string(status),
		fmt.Sprintf("process exited with code %d", exitCode),
		string(ConfidenceExplicit),
		string(status),
		fmt.Sprintf("process exited with code %d", exitCode),
		string(ConfidenceExplicit),
		exitCode,
		timeToText(now),
		sessionID,
	)
	if err != nil {
		return fmt.Errorf("record exit: %w", err)
	}
	return nil
}

func (s *Store) SetPinned(ctx context.Context, sessionID string, pinned bool) error {
	return s.setBoolField(ctx, sessionID, "is_pinned", pinned)
}

func (s *Store) SetArchived(ctx context.Context, sessionID string, archived bool) error {
	return s.setBoolField(ctx, sessionID, "is_archived", archived)
}

func (s *Store) SetNotes(ctx context.Context, sessionID, notes string) error {
	_, err := s.db.ExecContext(ctx, `
UPDATE sessions
SET notes = ?, updated_at = ?
WHERE session_id = ?
`, notes, timeToText(s.now().UTC()), sessionID)
	if err != nil {
		return fmt.Errorf("set notes: %w", err)
	}
	return nil
}

func (s *Store) SetManualStatus(ctx context.Context, sessionID string, status Status) error {
	now := timeToText(s.now().UTC())
	if status == "" {
		_, err := s.db.ExecContext(ctx, `
UPDATE sessions
SET
	manual_status = NULL,
	status = auto_status,
	status_detail = auto_status_detail,
	status_confidence = auto_status_confidence,
	updated_at = ?
WHERE session_id = ?
`, now, sessionID)
		if err != nil {
			return fmt.Errorf("clear manual status: %w", err)
		}
		return nil
	}

	_, err := s.db.ExecContext(ctx, `
UPDATE sessions
SET manual_status = ?, status = ?, status_detail = ?, status_confidence = ?, updated_at = ?
WHERE session_id = ?
`,
		string(status),
		string(status),
		"manually overridden",
		string(ConfidenceManual),
		now,
		sessionID,
	)
	if err != nil {
		return fmt.Errorf("set manual status: %w", err)
	}
	return nil
}

func (s *Store) ReconcileOpenSessions(ctx context.Context) ([]Session, error) {
	rows, err := s.db.QueryContext(ctx, `
SELECT
	session_id, pid, process_start_time, tool, task, project_path, project_name,
	auto_status, auto_status_detail, auto_status_confidence,
	status, status_detail, status_confidence, window_id, is_pinned, is_archived,
	notes, created_at, last_active, updated_at, manual_status, exit_code
FROM sessions
WHERE status NOT IN (?, ?)
ORDER BY updated_at DESC
`, string(StatusDone), string(StatusError))
	if err != nil {
		return nil, fmt.Errorf("query sessions for reconciliation: %w", err)
	}
	defer rows.Close()

	var reconciled []Session
	for rows.Next() {
		sess, err := scanSession(rows)
		if err != nil {
			return nil, err
		}

		alive, err := processMatches(sess.PID, sess.ProcessStartTime)
		if err != nil {
			return nil, err
		}
		if !alive {
			exitCode := 1
			if err := s.RecordExit(ctx, sess.SessionID, exitCode); err != nil {
				return nil, err
			}
			sess.Status = StatusError
			sess.StatusDetail = "wrapper lost or process exited"
			sess.ExitCode = &exitCode
		}

		reconciled = append(reconciled, sess)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate reconciliation rows: %w", err)
	}
	return reconciled, nil
}

func processMatches(pid int, expectedStart int64) (bool, error) {
	if pid <= 0 {
		return false, nil
	}
	if _, err := os.FindProcess(pid); err != nil {
		return false, nil
	}
	if err := signalZero(pid); err != nil {
		return false, nil
	}
	if expectedStart == 0 {
		return true, nil
	}
	start, err := processStartTime(pid)
	if err != nil {
		return false, err
	}
	return start == expectedStart, nil
}

func ProcessStartTime(pid int) (int64, error) {
	return processStartTime(pid)
}

func (s *Store) setBoolField(ctx context.Context, sessionID, field string, value bool) error {
	if !allowedBoolField(field) {
		return fmt.Errorf("unsupported bool field %q", field)
	}

	query := fmt.Sprintf(`
UPDATE sessions
SET %s = ?, updated_at = ?
WHERE session_id = ?
`, field)
	_, err := s.db.ExecContext(ctx, query, boolToInt(value), timeToText(s.now().UTC()), sessionID)
	if err != nil {
		return fmt.Errorf("update %s: %w", field, err)
	}
	return nil
}

func allowedBoolField(field string) bool {
	switch field {
	case "is_pinned", "is_archived":
		return true
	default:
		return false
	}
}

type scanner interface {
	Scan(dest ...any) error
}

func scanSession(s scanner) (Session, error) {
	var sess Session
	var autoStatusText string
	var autoConfidenceText string
	var statusText string
	var confidenceText string
	var manualStatus sql.NullString
	var windowID sql.NullInt64
	var exitCode sql.NullInt64
	var createdAt string
	var lastActive string
	var updatedAt string
	var pinned int
	var archived int

	err := s.Scan(
		&sess.SessionID,
		&sess.PID,
		&sess.ProcessStartTime,
		&sess.Tool,
		&sess.Task,
		&sess.ProjectPath,
		&sess.ProjectName,
		&autoStatusText,
		&sess.AutoDetail,
		&autoConfidenceText,
		&statusText,
		&sess.StatusDetail,
		&confidenceText,
		&windowID,
		&pinned,
		&archived,
		&sess.Notes,
		&createdAt,
		&lastActive,
		&updatedAt,
		&manualStatus,
		&exitCode,
	)
	if err != nil {
		return Session{}, err
	}

	sess.AutoStatus = NormalizeStatus(autoStatusText)
	sess.AutoConfidence = Confidence(strings.TrimSpace(autoConfidenceText))
	sess.Status = NormalizeStatus(statusText)
	sess.StatusConfidence = Confidence(strings.TrimSpace(confidenceText))
	sess.IsPinned = pinned == 1
	sess.IsArchived = archived == 1
	if windowID.Valid {
		sess.WindowID = int(windowID.Int64)
	}
	if manualStatus.Valid {
		sess.ManualStatus = NormalizeStatus(manualStatus.String)
	}
	if exitCode.Valid {
		value := int(exitCode.Int64)
		sess.ExitCode = &value
	}

	var parseErr error
	sess.CreatedAt, parseErr = time.Parse(time.RFC3339, createdAt)
	if parseErr != nil {
		return Session{}, fmt.Errorf("parse created_at: %w", parseErr)
	}
	sess.LastActive, parseErr = time.Parse(time.RFC3339, lastActive)
	if parseErr != nil {
		return Session{}, fmt.Errorf("parse last_active: %w", parseErr)
	}
	sess.UpdatedAt, parseErr = time.Parse(time.RFC3339, updatedAt)
	if parseErr != nil {
		return Session{}, fmt.Errorf("parse updated_at: %w", parseErr)
	}

	return sess, nil
}

func timeToText(t time.Time) string {
	return t.UTC().Format(time.RFC3339)
}

func boolToInt(v bool) int {
	if v {
		return 1
	}
	return 0
}

func nullableInt(v int) any {
	if v == 0 {
		return nil
	}
	return v
}

func nullableStatus(status Status) any {
	if status == "" {
		return nil
	}
	return string(status)
}

func nullableExitCode(exitCode *int) any {
	if exitCode == nil {
		return nil
	}
	return *exitCode
}
