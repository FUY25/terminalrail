package session

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"terminalrail/internal/app"
)

func TestManualStatusClearRestoresAutoState(t *testing.T) {
	tempDir := t.TempDir()
	paths := app.Paths{
		RootDir: tempDir,
		DBPath:  filepath.Join(tempDir, "state.db"),
		PeekDir: filepath.Join(tempDir, "peek"),
	}

	store, err := Open(paths, AccessWriter)
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer store.Close()

	now := time.Date(2026, 3, 25, 10, 0, 0, 0, time.UTC)
	store.now = func() time.Time { return now }

	ctx := context.Background()
	err = store.CreateSession(ctx, Session{
		SessionID:        "session-1",
		PID:              1234,
		ProcessStartTime: 99,
		Tool:             "claude",
		ProjectPath:      "/tmp/project",
		ProjectName:      "project",
		Status:           StatusRunning,
		StatusDetail:     "started",
		StatusConfidence: ConfidenceExplicit,
		CreatedAt:        now,
		LastActive:       now,
		UpdatedAt:        now,
	})
	if err != nil {
		t.Fatalf("create session: %v", err)
	}

	now = now.Add(15 * time.Second)
	err = store.ApplyDetection(ctx, "session-1", Detection{
		Status:     StatusNeedsInput,
		Detail:     "no output for 10s",
		Confidence: ConfidenceHeuristic,
		LastActive: now,
	})
	if err != nil {
		t.Fatalf("apply detection: %v", err)
	}

	if err := store.SetManualStatus(ctx, "session-1", StatusError); err != nil {
		t.Fatalf("set manual status: %v", err)
	}

	now = now.Add(2 * time.Minute)
	err = store.ApplyDetection(ctx, "session-1", Detection{
		Status:     StatusQuiet,
		Detail:     "no activity for 2m",
		Confidence: ConfidenceExplicit,
		LastActive: now,
	})
	if err != nil {
		t.Fatalf("apply detection during manual override: %v", err)
	}

	sess, err := store.GetSession(ctx, "session-1")
	if err != nil {
		t.Fatalf("get session with manual override: %v", err)
	}
	if sess.Status != StatusError {
		t.Fatalf("expected effective status to stay manual error, got %s", sess.Status)
	}
	if sess.AutoStatus != StatusQuiet {
		t.Fatalf("expected auto status to keep updating, got %s", sess.AutoStatus)
	}

	if err := store.SetManualStatus(ctx, "session-1", ""); err != nil {
		t.Fatalf("clear manual status: %v", err)
	}

	sess, err = store.GetSession(ctx, "session-1")
	if err != nil {
		t.Fatalf("get session after clearing manual override: %v", err)
	}
	if sess.Status != StatusQuiet {
		t.Fatalf("expected status to restore auto quiet, got %s", sess.Status)
	}
	if sess.ManualStatus != "" {
		t.Fatalf("expected manual status to be cleared, got %s", sess.ManualStatus)
	}
}
