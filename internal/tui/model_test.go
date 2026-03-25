package tui

import (
	"testing"
	"time"

	"terminalrail/internal/session"
)

func TestBuildRowsGroupsByFullProjectPath(t *testing.T) {
	now := time.Date(2026, 3, 25, 10, 0, 0, 0, time.UTC)
	rows := buildRows([]session.Session{
		{
			SessionID:   "a",
			ProjectPath: "/work/client/api",
			ProjectName: "api",
			Status:      session.StatusRunning,
			LastActive:  now,
			CreatedAt:   now,
		},
		{
			SessionID:   "b",
			ProjectPath: "/work/server/api",
			ProjectName: "api",
			Status:      session.StatusRunning,
			LastActive:  now.Add(-time.Minute),
			CreatedAt:   now.Add(-time.Minute),
		},
	}, true, map[string]bool{})

	if len(rows) != 4 {
		t.Fatalf("expected 4 rows for two separate project groups, got %d", len(rows))
	}
	if rows[0].Kind != rowHeader || rows[2].Kind != rowHeader {
		t.Fatalf("expected separate headers at rows 0 and 2, got %#v", rows)
	}
	if rows[0].Project == rows[2].Project {
		t.Fatalf("expected unique project keys, got %q", rows[0].Project)
	}
	if rows[0].ProjectLabel != "api" || rows[2].ProjectLabel != "api" {
		t.Fatalf("expected compact display label to remain basename, got %q and %q", rows[0].ProjectLabel, rows[2].ProjectLabel)
	}
}

func TestVisibleRowsKeepsSelectionInViewport(t *testing.T) {
	rows := []row{
		{Kind: rowHeader, Project: "/p1", ProjectLabel: "p1"},
		{Kind: rowSession, SessionID: "1"},
		{Kind: rowSession, SessionID: "2"},
		{Kind: rowHeader, Project: "/p2", ProjectLabel: "p2"},
		{Kind: rowSession, SessionID: "3"},
		{Kind: rowSession, SessionID: "4"},
	}

	visible, start := visibleRows(rows, 5, 6)
	if start != 4 {
		t.Fatalf("expected viewport to scroll near selected row, got start %d", start)
	}
	if len(visible) != 2 {
		t.Fatalf("expected only rows that fit in 6 lines, got %d", len(visible))
	}
	if visible[0].SessionID != "3" || visible[1].SessionID != "4" {
		t.Fatalf("expected selected session and trailing context, got %#v", visible)
	}
}
