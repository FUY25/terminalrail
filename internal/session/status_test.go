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
