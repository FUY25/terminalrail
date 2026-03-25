# Open Source Reference

Research conducted 2026-03-25 for TerminalRail implementation.

## Key Design Distinction

Every competitor in this space (claude-squad, agent-deck, opencode) takes the **full
screen**. TerminalRail is intentionally different: a **narrow rail** pinned to the left
edge — minimal cards, not a dashboard. Think macOS Stage Manager, not tmux. This means:

- The TUI runs in a narrow terminal window (~30-40 columns), not full-screen
- Cards must be scannable at a glance in compressed horizontal space
- No split-pane detail views — Peek opens inline or in a modal overlay
- The rail earns permanence by staying quiet and compact

This distinction affects which patterns we borrow. Full-screen layout references
(gh-dash, lazydocker) inform component usage but NOT layout strategy.

---

## Direct Competitors

### smtg-ai/claude-squad
- **URL:** https://github.com/smtg-ai/claude-squad
- **Stars:** 6.6k | **License:** AGPL-3.0 (cannot copy code)
- **Tech:** Go + Bubble Tea + Lip Gloss + tmux + git worktrees
- **Architecture:** Each AI process runs in a named tmux session. Polls `tmux capture-pane` for preview. Session lifecycle: Start/Pause/Resume/Kill/Preview.
- **Study:** `session/instance.go` — lifecycle state machine (Running/Ready/Loading/Paused)
- **Limitation:** Full-screen TUI. Polls tmux (100-200ms lag, lossy ANSI).
- **DO NOT copy code** — AGPL license.

### asheshgoplani/agent-deck
- **URL:** https://github.com/asheshgoplani/agent-deck
- **Stars:** 1.7k | **License:** MIT
- **Tech:** Go + Bubble Tea
- **Study:** Session state polling with 4 visual states (active/awaiting/ready/error). MCP Socket Pool (shared Unix sockets, 85-90% memory reduction). Cost tracking across 9 models. Web mode with xterm.js.
- **Limitation:** Full-screen TUI.

### opencode-ai/opencode (now charmbracelet/crush)
- **URL:** https://github.com/opencode-ai/opencode
- **Stars:** 11.6k | **License:** MIT
- **Tech:** Go + Bubble Tea + SQLite
- **Study:** Best reference for **SQLite session persistence** in Bubble Tea. Session switcher (Ctrl+A). Vim keybindings. Acquired by Charm.
- **Limitation:** Full-screen TUI.

### izll/agent-session-manager (asmgr)
- **URL:** https://github.com/izll/agent-session-manager
- **Stars:** 3 | **License:** MIT
- **Tech:** Go + Bubble Tea + Lip Gloss + tmux
- **Study:** Per-agent status detection — `status_detector.go` + `filters/` (claude.go, gemini.go) for parsing agent-specific output patterns. Activity detection with 3 states (busy/waiting/idle). `views_preview.go` has ANSI-aware preview pane.
- **Directly reusable patterns** for status detection.

### Sean0628/kage
- **URL:** https://github.com/Sean0628/kage
- **Stars:** 1 | **License:** MIT
- **Tech:** Go + Bubble Tea + tmux + git worktrees
- **Study:** Clean, minimal codebase. Config-driven pane layout (YAML). Coordinator mode with MCP server.

### fynnfluegge/agtx
- **URL:** https://github.com/fynnfluegge/agtx
- **Stars:** 688 | **License:** Apache 2.0
- **Tech:** Rust (not Go)
- **Study:** Three-layer tmux isolation. Phase-based workflow (planning/implementation/review).

### GarrickZ2/grove
- **URL:** https://github.com/GarrickZ2/grove
- **Stars:** 25 | **License:** MIT
- **Tech:** Rust + TypeScript (Tauri)
- **Study:** Kanban layout for parallel AI tasks. Built-in MCP server.

---

## Libraries to Use Directly

### creack/pty — PTY Allocation
- **URL:** https://github.com/creack/pty
- **Stars:** 2k | **License:** MIT | **Used by:** 25,300+ projects
- `pty.Start(cmd)` returns `*os.File` (pty master fd)
- `pty.InheritSize(os.Stdin, ptmx)` propagates SIGWINCH
- Pattern: `go io.Copy(ptmx, os.Stdin)` / `io.Copy(os.Stdout, ptmx)`
- For TerminalRail: replace os.Stdin/os.Stdout with custom readers/writers for tee-ing to ring buffer

### charmbracelet/bubbles — TUI Components
- **URL:** https://github.com/charmbracelet/bubbles
- **Stars:** 8.1k | **License:** MIT
- `list` — session card list (built-in pagination, fuzzy filter, spinner)
- `viewport` — scrollable content for Peek overlay
- `spinner` — per-session "thinking" indicator
- `stopwatch` — session duration display
- `textinput` — search bar, notes input
- `key` — keybinding system with auto-generated help

### andybrewer/mack — macOS osascript Wrapper
- **URL:** https://github.com/andybrewer/mack
- **Stars:** 346 | **License:** MIT
- `mack.Tell("Terminal", ...)` — window focus (Jump)
- `mack.Notify(...)` — desktop notifications (needs_input)
- Lightweight alternative to raw osascript exec

### charmbracelet/x (xpty + vt) — Experimental
- **URL:** https://github.com/charmbracelet/x
- `xpty` — cross-platform PTY interface (alternative to creack/pty)
- `vt` — virtual terminal emulator in Go (capture/replay terminal output)
- Stays in Charm ecosystem but experimental

---

## Layout References

### dlvhdr/gh-dash
- **URL:** https://github.com/dlvhdr/gh-dash
- **Stars:** 11.1k | **License:** MIT
- Best reference for list+detail layout in Bubble Tea
- `lipgloss.JoinHorizontal` for split pane math
- Theme system for swappable colors
- **Note:** Full-screen layout — adapt patterns for narrow rail width

### aaronjanse/3mux
- **URL:** https://github.com/aaronjanse/3mux
- **Stars:** 1.8k | **License:** MIT
- Reusable packages: `vterm` (virtual terminal), `ecma48` (ANSI parsing)
- Tiling window manager logic in `wm` package

### mogglemoss/lazytailscale
- **URL:** https://github.com/mogglemoss/lazytailscale
- **Stars:** 1 | **License:** MIT
- Cleanest minimal two-pane Bubble Tea example
- `tea.ExecProcess` for clean terminal handoff

---

## Process Management

### jpillora/overseer
- **URL:** https://github.com/jpillora/overseer
- **Stars:** 2.4k | **License:** MIT
- Master/child process model for graceful restarts

### AgustinSRG/go-child-process-manager
- **URL:** https://github.com/AgustinSRG/go-child-process-manager
- Ensures child processes terminate when parent dies

---

## Ecosystem Catalog

### andyrewlee/awesome-agent-orchestrators
- **URL:** https://github.com/andyrewlee/awesome-agent-orchestrators
- **Stars:** 116
- Curated list of 36+ parallel agent runner tools
- Notable entries: dmux, constellagent (macOS native), crystal, superset, symphony

---

## Architectural Insight

**EUREKA: Native pty vs tmux delegation**

Every competitor delegates pty management to tmux and polls `tmux capture-pane` for
output. This introduces 100-200ms lag and lossy ANSI rendering.

TerminalRail uses native pty via `creack/pty` with a direct ring-buffer reader on
the pty fd. This gives:
- Near-zero latency for status detection
- Perfect ANSI fidelity in the ring buffer
- No tmux dependency
- Simpler architecture (no tmux session lifecycle to manage)

Trade-off: tmux gives free session persistence (detach/reattach). TerminalRail doesn't
need this — sessions run in Terminal.app windows, not tmux panes.

---

## What NOT to Use

- **gocui** (used by lazygit, lazydocker) — imperative model, architecturally different from Bubble Tea
- **AGPL code** (claude-squad, openkanban) — copyleft, cannot incorporate
- **tmux as pty relay** — adds dependency, introduces lag, not needed for our architecture
- **Full-screen layout patterns** — TerminalRail is a narrow rail, not a dashboard
