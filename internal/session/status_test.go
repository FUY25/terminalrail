package session

import (
	"testing"
	"time"
)

func TestDetectorTransitions(t *testing.T) {
	base := time.Date(2026, 3, 25, 10, 0, 0, 0, time.UTC)
	detector := NewDetector("claude", base)

	if got := detector.Tick(base.Add(5 * time.Second)); got.Status != StatusRunning {
		t.Fatalf("expected running before idle threshold, got %s", got.Status)
	}

	waiting := detector.Tick(base.Add(15 * time.Second))
	if waiting.Status != StatusNeedsInput {
		t.Fatalf("expected needs_input after 15s, got %s", waiting.Status)
	}
	if waiting.Confidence != ConfidenceHeuristic {
		t.Fatalf("expected heuristic confidence, got %s", waiting.Confidence)
	}

	quiet := detector.Tick(base.Add(3 * time.Minute))
	if quiet.Status != StatusQuiet {
		t.Fatalf("expected quiet after 3m, got %s", quiet.Status)
	}

	stale := detector.Tick(base.Add(31 * time.Minute))
	if stale.Status != StatusStale {
		t.Fatalf("expected stale after 31m, got %s", stale.Status)
	}

	prompt := detector.Observe([]byte("\n> "), base.Add(32*time.Minute))
	if prompt.Status != StatusNeedsInput {
		t.Fatalf("expected prompt pattern to trigger needs_input, got %s", prompt.Status)
	}
	if prompt.Confidence != ConfidenceExplicit {
		t.Fatalf("expected explicit confidence for prompt pattern, got %s", prompt.Confidence)
	}
}

func TestNormalizeStatus(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  Status
	}{
		{name: "needs_input", input: "needs_input", want: StatusNeedsInput},
		{name: "running", input: "running", want: StatusRunning},
		{name: "quiet", input: "quiet", want: StatusQuiet},
		{name: "done", input: "done", want: StatusDone},
		{name: "error", input: "error", want: StatusError},
		{name: "stale", input: "stale", want: StatusStale},
		{name: "trim whitespace", input: " running ", want: StatusRunning},
		{name: "unknown", input: "paused", want: ""},
		{name: "empty", input: "", want: ""},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := NormalizeStatus(tc.input); got != tc.want {
				t.Fatalf("NormalizeStatus(%q) = %q, want %q", tc.input, got, tc.want)
			}
		})
	}
}
