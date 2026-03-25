# Engineer Handoff

You're building TerminalRail — a narrow TUI sidebar that tracks parallel AI terminal sessions (Claude Code, Codex CLI, Gemini CLI) on macOS.

## Read These (in order)

1. **`DESIGN.md`** — Source of truth. Has everything: architecture, data flow, schema, status model, feature scope, keyboard shortcuts, security requirements. Read the whole thing.

2. **`docs/UX_PRINCIPLES.md`** — How the UI should feel. Key constraint: this is a **narrow rail (~35 columns)**, not a full-screen dashboard. Cards must be compact and scannable.

3. **`docs/OPEN_SOURCE_REFERENCE.md`** — Libraries to use and open source projects to study. The "Libraries to Use Directly" section tells you exactly which Go packages to import. The "Direct Competitors" section shows how others solved similar problems (but they all go full-screen — we don't).

4. **`TODOS.md`** — Deferred features. Don't build these — they're listed so you know what's intentionally out of scope.

5. **`docs/designs/tui-session-rail.md`** — CEO plan with scope decisions. Useful for understanding WHY certain features were accepted/deferred. Optional reading.

## Key Libraries

| Purpose | Package |
|---------|---------|
| TUI framework | `github.com/charmbracelet/bubbletea` |
| TUI styling | `github.com/charmbracelet/lipgloss` |
| TUI components (list, viewport, textinput, spinner) | `github.com/charmbracelet/bubbles` |
| PTY allocation | `github.com/creack/pty` |
| SQLite (CGo-free) | `modernc.org/sqlite` |
| osascript wrapper (evaluate, or use raw exec) | `github.com/andybrewer/mack` |

## Reference Repos (study, don't copy)

- **`izll/agent-session-manager`** (MIT) — closest pattern to what we're building. Study `status_detector.go` and `filters/` for per-agent prompt detection (claude.go, gemini.go). Study `views_preview.go` for ANSI-aware preview.
- **`dlvhdr/gh-dash`** (MIT) — best Bubble Tea list+detail layout reference. Study `internal/tui/ui.go` for layout math.
- **`smtg-ai/claude-squad`** (AGPL — read only, don't copy code) — study `session/instance.go` for session lifecycle state machine.

## Architecture (30-second version)

```
tr claude "fix auth"          tr (no args)
       │                           │
       ▼                           ▼
  osascript opens             Bubble Tea TUI
  Terminal.app window         (~35 col rail)
       │                           │
       ▼                           │
  tr _exec                         │
    ├── pty.Start(claude)          │
    ├── relay I/O                  │
    ├── ring buffer (100 ln)       │
    ├── status detection           │
    ├── UDS server ◄───── peek ────┘
    └── SQLite writer ──▶ SQLite ◀── polls 500ms
```

Two separate processes communicate through SQLite (for session state) and Unix domain sockets (for Peek data). They never share memory.

## Build Order

1. **Foundation**: `go mod init`, SQLite schema, session CRUD (`internal/session/store.go`)
2. **Wrapper**: pty relay, status detection, ring buffer, UDS server (`internal/wrapper/`)
3. **Launcher**: osascript launch chain — `tr claude "task"` opens Terminal.app window running `tr _exec` (`internal/wrapper/launch.go`)
4. **Rail TUI**: Bubble Tea model, card rendering, SQLite polling (`internal/tui/`)
5. **Features**: Jump (osascript focus), Peek (UDS connect), Pin, Archive, Search, Notes, Notifications

Each layer is independently testable. The wrapper works without the TUI. The TUI works without the launcher (insert test rows into SQLite manually).

## Critical Details You'll Miss If You Skim

- **Narrow rail, not full-screen.** The TUI runs in a ~35-column terminal window pinned to the left. Every card is ~3 lines. Don't build a split-pane layout.
- **Ring buffer is memory-only.** Terminal output (which contains code, secrets, credentials) is NEVER persisted to disk. The ring buffer lives in the wrapper's memory and is served over a Unix domain socket.
- **Peek uses Unix domain sockets.** The wrapper creates `~/.terminalrail/peek/{session_id}.sock`. The TUI connects when user presses `p`. If socket is gone, show "Peek unavailable".
- **SQLite concurrent access.** WAL mode. Writer connections: `MaxOpenConns(1)`. Reader connections: unbounded. `PRAGMA busy_timeout = 5000; PRAGMA synchronous = NORMAL;`
- **osascript input sanitization.** Task text passed to AppleScript must have single quotes escaped and control characters stripped. This prevents injection.
- **Status detection is heuristic.** `needs_input` detection uses prompt pattern matching + 10s timeout fallback. It will be wrong ~20% of the time. Manual override (`s` key) is the escape valve. Show "likely waiting" not "waiting" when confidence is low.
- **PID reuse protection.** Store process `start_time` alongside PID in SQLite. Compare during PID reconciliation on TUI startup.
- **Launch chain hardening.** The osascript → Terminal.app → `tr _exec` chain must: use absolute path to `tr` binary, pass cwd as argument, handle PATH propagation for the new shell.

## What NOT to Build

- No process kill / close — soft triage only
- No passive session discovery — only wrapper-launched sessions
- No disk logging of terminal output
- No embedded terminal in the TUI
- No team/sharing features
- No Homebrew distribution (V1 is `go install`)

## File Structure (expected)

```
terminalrail/
├── main.go                        # CLI dispatch: tr vs tr _exec vs tr <tool>
├── go.mod
├── internal/
│   ├── session/
│   │   ├── store.go               # SQLite CRUD + schema migration
│   │   └── status.go              # Status detection (prompt patterns + timeouts)
│   ├── wrapper/
│   │   ├── pty.go                 # PTY relay + ring buffer + UDS server
│   │   └── launch.go             # osascript launch chain
│   └── tui/
│       ├── model.go               # Bubble Tea model (Init/Update/View)
│       ├── view.go                # Card rendering for narrow width
│       └── keys.go                # Keybindings
├── DESIGN.md                      # Source of truth
├── TODOS.md                       # Deferred features
├── README.md
└── docs/
    ├── UX_PRINCIPLES.md
    ├── OPEN_SOURCE_REFERENCE.md
    └── designs/
        └── tui-session-rail.md    # CEO plan
```
