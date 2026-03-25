package wrapper

import "testing"

func TestShellQuote(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  string
	}{
		{name: "empty", input: "", want: "''"},
		{name: "simple", input: "claude", want: "'claude'"},
		{name: "spaces", input: "fix auth bug", want: "'fix auth bug'"},
		{name: "embedded quote", input: "it's live", want: "'it'\\''s live'"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := shellQuote(tc.input); got != tc.want {
				t.Fatalf("shellQuote(%q) = %q, want %q", tc.input, got, tc.want)
			}
		})
	}
}

func TestEscapeAppleScriptString(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  string
	}{
		{name: "empty", input: "", want: ""},
		{name: "quotes", input: `say "hi"`, want: `say \"hi\"`},
		{name: "backslash", input: `a\b`, want: `a\\b`},
		{name: "both", input: `a\"b`, want: `a\\\"b`},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := escapeAppleScriptString(tc.input); got != tc.want {
				t.Fatalf("escapeAppleScriptString(%q) = %q, want %q", tc.input, got, tc.want)
			}
		})
	}
}

func TestSanitizeAppleScriptText(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  string
	}{
		{name: "clean", input: "hello world", want: "hello world"},
		{name: "strip newline and carriage return", input: "a\nb\rc", want: "abc"},
		{name: "preserve tab", input: "a\tb", want: "a\tb"},
		{name: "strip null", input: "a\x00b", want: "ab"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := sanitizeAppleScriptText(tc.input); got != tc.want {
				t.Fatalf("sanitizeAppleScriptText(%q) = %q, want %q", tc.input, got, tc.want)
			}
		})
	}
}

func TestBuildLaunchCommand(t *testing.T) {
	tests := []struct {
		name       string
		binaryPath string
		tool       string
		task       string
		cwd        string
		want       string
	}{
		{
			name:       "basic",
			binaryPath: "/usr/local/bin/tr",
			tool:       "claude",
			task:       "fix auth",
			cwd:        "/tmp/project",
			want:       "cd '/tmp/project' && exec '/usr/local/bin/tr' _exec --tool 'claude' --cwd '/tmp/project' --task 'fix auth'",
		},
		{
			name:       "omit empty task",
			binaryPath: "/usr/local/bin/tr",
			tool:       "codex",
			task:       "",
			cwd:        "/tmp/project",
			want:       "cd '/tmp/project' && exec '/usr/local/bin/tr' _exec --tool 'codex' --cwd '/tmp/project'",
		},
		{
			name:       "spaces in path",
			binaryPath: "/Applications/Terminal Rail/tr",
			tool:       "gemini",
			task:       "ship it",
			cwd:        "/tmp/my project",
			want:       "cd '/tmp/my project' && exec '/Applications/Terminal Rail/tr' _exec --tool 'gemini' --cwd '/tmp/my project' --task 'ship it'",
		},
		{
			name:       "quotes in path and task",
			binaryPath: "/tmp/it's/tr",
			tool:       "claude",
			task:       "review it's done",
			cwd:        "/tmp/it's/project",
			want:       "cd '/tmp/it'\\''s/project' && exec '/tmp/it'\\''s/tr' _exec --tool 'claude' --cwd '/tmp/it'\\''s/project' --task 'review it'\\''s done'",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := buildLaunchCommand(tc.binaryPath, tc.tool, tc.task, tc.cwd); got != tc.want {
				t.Fatalf("buildLaunchCommand() = %q, want %q", got, tc.want)
			}
		})
	}
}
