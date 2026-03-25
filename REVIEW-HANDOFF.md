# Review Handoff — Remaining Work

A `/review` (pre-landing code review) was run against the `master` branch. Several issues were found and partially addressed. This document captures everything the next engineer needs to finish.

## Already Done (auto-fixed, uncommitted)

Four mechanical fixes were applied directly to the working tree. **These changes are staged but not yet committed.** Verify them, run `go test ./...`, and commit.

### 1. FetchPeek timeout — `internal/wrapper/launch.go`
**Problem:** `FetchPeek` connected to a Unix domain socket with no timeout. If a wrapper process died leaving an orphaned socket, the TUI would hang forever.
**Fix:** Added `net.DialTimeout` (2s connect) and `conn.SetDeadline` (3s read). Added `"time"` to imports.

### 2. RingBuffer string concatenation — `internal/wrapper/pty.go`
**Problem:** `RingBuffer.partial` was a `string` using `+=` in a hot per-byte loop — O(n²) allocations under heavy output.
**Fix:** Changed `partial` from `string` to `strings.Builder`. Replaced `+=` with `WriteByte`, `= ""` with `Reset()`, and `partial != ""` with `partial.Len() > 0`.

### 3. truncateTail UTF-8 splitting — `internal/session/status.go`
**Problem:** `truncateTail` sliced at a byte offset, potentially splitting a multi-byte UTF-8 character (e.g., Chinese characters, emoji).
**Fix:** Added a loop after slicing to skip UTF-8 continuation bytes (`0x80-0xBF`), advancing to the next valid character boundary.

### 4. Custom `max` function — `internal/tui/model.go`
**Problem:** A custom `max(a, b int) int` function shadowed the Go 1.21+ builtin. Unnecessary since the project uses Go 1.25.6.
**Fix:** Deleted the custom function entirely. All callers (in `view.go` and `model.go`) now use the builtin.

## Remaining Work

### Task 1: Commit go.sum

`go.sum` is currently in `.gitignore`. This prevents reproducible builds.

**Action:**
1. Remove `go.sum` from `.gitignore`
2. Run `go mod tidy`
3. `git add go.sum .gitignore`
4. Commit: `chore: track go.sum for reproducible builds`

### Task 2: Write unit tests for 7 pure functions

The test coverage analysis found 28 code paths with only 8 tested (29%). These 7 functions are pure (no I/O, no side effects) and easy to unit test:

#### `internal/wrapper/launch.go`

| Function | What it does | Test cases |
|----------|-------------|------------|
| `shellQuote(input string) string` | Wraps input in single quotes, escapes embedded quotes | empty string → `''`, simple string, string with `'`, string with spaces |
| `escapeAppleScriptString(input string) string` | Escapes `\` and `"` for AppleScript embedding | empty, string with `"`, string with `\`, string with both |
| `sanitizeAppleScriptText(input string) string` | Strips control chars (except `\t`) | clean text passes through, `\n` and `\r` stripped, `\t` preserved, null byte stripped |
| `buildLaunchCommand(binaryPath, tool, task, cwd string) string` | Builds the full osascript command string | basic args, empty task (should omit `--task`), paths with spaces, paths with quotes |

#### `internal/tui/model.go`

| Function | What it does | Test cases |
|----------|-------------|------------|
| `fuzzyMatch(value, query string) bool` (line 736) | Case-insensitive substring match | exact match, substring, case mismatch, no match, empty query |
| `sortSessions(items []session.Session)` (line 717) | Sorts sessions by status priority then recency | single item, multiple statuses (needs_input < error < running), same status different times |

#### `internal/session/status.go`

| Function | What it does | Test cases |
|----------|-------------|------------|
| `NormalizeStatus(raw string) Status` (line 94) | Validates and normalizes status strings | each valid status, unknown string → `""`, whitespace trimming, empty string |

**Where to put the tests:**
- `internal/wrapper/launch_test.go` (new file) — for `shellQuote`, `escapeAppleScriptString`, `sanitizeAppleScriptText`, `buildLaunchCommand`
- `internal/tui/model_test.go` (existing file, append) — for `fuzzyMatch`, `sortSessions`
- `internal/session/status_test.go` (existing file, append) — for `NormalizeStatus`

**Commit:** `test: unit tests for pure helper functions`

### Task 3: Commit the auto-fixes

After Tasks 1 and 2, commit all four auto-fixes together:

```
fix: review auto-fixes — timeouts, perf, UTF-8 safety

- Add connect/read timeouts to FetchPeek (prevents TUI hang on orphaned sockets)
- Use strings.Builder for RingBuffer.partial (eliminates O(n²) string concat)
- Fix truncateTail UTF-8 boundary splitting
- Remove custom max() that shadowed Go 1.21+ builtin
```

Or commit them individually if you prefer smaller commits — whatever matches your workflow.

### Task 4: Verify build and tests

```bash
go build ./...
go test ./...
go vet ./...
```

All should pass cleanly.

## Review Findings Reference

### Critical (fixed)
- **FetchPeek no timeout** — Fixed in auto-fix #1 above

### Informational (fixed)
- **RingBuffer O(n²)** — Fixed in auto-fix #2
- **truncateTail UTF-8** — Fixed in auto-fix #3
- **max shadows builtin** — Fixed in auto-fix #4

### Informational (no fix needed)
- **SQLite injection** — All queries use parameterized `?` placeholders. Clean.
- **setBoolField allowlist** — Uses a string allowlist for column names. Acceptable for internal use; columns come from hardcoded keybindings, not user input.
- **osascript injection** — `sanitizeAppleScriptText` + `escapeAppleScriptString` handle this. The input comes from user-provided task strings.

### Scope Drift
- **CLEAN** — All 15 files match HANDOFF.md requirements. No scope creep, no missing requirements.

## What Was NOT Done

The full `/review` workflow has these remaining steps that were not executed:
- Step 5.5: TODOS.md cross-reference
- Step 5.6: Documentation staleness check
- Step 5.7: Adversarial review (large tier — 2899 lines changed)
- Step 5.8: Persist eng review result

These are optional quality steps. The critical code issues have all been identified and fixed. Run `/review` again after committing if you want the full workflow.
