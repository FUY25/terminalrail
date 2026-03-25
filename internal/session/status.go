package session

import (
	"regexp"
	"strings"
	"time"
)

type Status string

const (
	StatusNeedsInput Status = "needs_input"
	StatusRunning    Status = "running"
	StatusQuiet      Status = "quiet"
	StatusDone       Status = "done"
	StatusError      Status = "error"
	StatusStale      Status = "stale"
)

type Confidence string

const (
	ConfidenceExplicit  Confidence = "explicit"
	ConfidenceHeuristic Confidence = "heuristic"
	ConfidenceManual    Confidence = "manual"
)

type Detection struct {
	Status     Status
	Detail     string
	Confidence Confidence
	LastActive time.Time
}

func (d Detection) EffectiveStatus(manual Status) Status {
	if manual != "" {
		return manual
	}
	return d.Status
}

func AllStatuses() []Status {
	return []Status{
		StatusNeedsInput,
		StatusRunning,
		StatusQuiet,
		StatusDone,
		StatusError,
		StatusStale,
	}
}

func StatusPriority(status Status) int {
	switch status {
	case StatusNeedsInput:
		return 0
	case StatusError:
		return 1
	case StatusRunning:
		return 2
	case StatusQuiet:
		return 3
	case StatusDone:
		return 4
	case StatusStale:
		return 5
	default:
		return 6
	}
}

func StatusLabel(status Status, confidence Confidence) string {
	if status == StatusNeedsInput && confidence == ConfidenceHeuristic {
		return "likely waiting"
	}
	switch status {
	case StatusNeedsInput:
		return "waiting"
	case StatusRunning:
		return "running"
	case StatusQuiet:
		return "quiet"
	case StatusDone:
		return "done"
	case StatusError:
		return "error"
	case StatusStale:
		return "stale"
	default:
		return string(status)
	}
}

func NormalizeStatus(raw string) Status {
	status := Status(strings.TrimSpace(raw))
	switch status {
	case StatusNeedsInput, StatusRunning, StatusQuiet, StatusDone, StatusError, StatusStale:
		return status
	default:
		return ""
	}
}

type Detector struct {
	tool          string
	lastOutput    time.Time
	lastPromptHit time.Time
	tail          string
	patterns      []*regexp.Regexp
}

func NewDetector(tool string, now time.Time) *Detector {
	return &Detector{
		tool:       tool,
		lastOutput: now,
		patterns:   promptPatterns(tool),
	}
}

func (d *Detector) Observe(chunk []byte, now time.Time) Detection {
	text := string(chunk)
	d.lastOutput = now
	d.tail = truncateTail(d.tail + text)

	for _, pattern := range d.patterns {
		if pattern.MatchString(d.tail) {
			d.lastPromptHit = now
			return Detection{
				Status:     StatusNeedsInput,
				Detail:     "prompt pattern matched",
				Confidence: ConfidenceExplicit,
				LastActive: now,
			}
		}
	}

	return Detection{
		Status:     StatusRunning,
		Detail:     "stdout activity",
		Confidence: ConfidenceExplicit,
		LastActive: now,
	}
}

func (d *Detector) Tick(now time.Time) Detection {
	inactiveFor := now.Sub(d.lastOutput)

	switch {
	case inactiveFor >= 30*time.Minute:
		return Detection{
			Status:     StatusStale,
			Detail:     "no activity for 30m",
			Confidence: ConfidenceExplicit,
			LastActive: d.lastOutput,
		}
	case inactiveFor >= 2*time.Minute:
		return Detection{
			Status:     StatusQuiet,
			Detail:     "no activity for 2m",
			Confidence: ConfidenceExplicit,
			LastActive: d.lastOutput,
		}
	case inactiveFor >= 10*time.Second:
		detail := "no output for 10s"
		confidence := ConfidenceHeuristic
		if !d.lastPromptHit.IsZero() && now.Sub(d.lastPromptHit) <= 30*time.Second {
			detail = "recent prompt pattern plus inactivity"
			confidence = ConfidenceExplicit
		}
		return Detection{
			Status:     StatusNeedsInput,
			Detail:     detail,
			Confidence: confidence,
			LastActive: d.lastOutput,
		}
	default:
		return Detection{
			Status:     StatusRunning,
			Detail:     "active recently",
			Confidence: ConfidenceExplicit,
			LastActive: d.lastOutput,
		}
	}
}

func promptPatterns(tool string) []*regexp.Regexp {
	common := []*regexp.Regexp{
		regexp.MustCompile(`(?m)(press enter to continue|press any key to continue)`),
		regexp.MustCompile(`(?m)(continue\?|select an option)`),
	}

	switch strings.ToLower(tool) {
	case "claude":
		return append(common,
			regexp.MustCompile(`(?m)\n>\s*$`),
			regexp.MustCompile(`(?m)╭.*╮\s*$`),
		)
	case "codex":
		return append(common,
			regexp.MustCompile(`(?m)\n›\s*$`),
			regexp.MustCompile(`(?m)\n>\s*$`),
		)
	case "gemini":
		return append(common,
			regexp.MustCompile(`(?m)\n>\s*$`),
			regexp.MustCompile(`(?m)\n\$\s*$`),
		)
	default:
		return append(common, regexp.MustCompile(`(?m)\n[>$›]\s*$`))
	}
}

func truncateTail(s string) string {
	if len(s) <= 512 {
		return s
	}
	t := s[len(s)-512:]
	// Skip any leading bytes that are UTF-8 continuation bytes (10xxxxxx)
	// to avoid splitting a multi-byte character at the boundary.
	for len(t) > 0 && t[0]&0xC0 == 0x80 {
		t = t[1:]
	}
	return t
}
