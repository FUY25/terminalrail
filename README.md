# TerminalRail

TerminalRail is a TUI session rail for managing parallel AI terminal sessions on macOS.

It reduces the cognitive burden of switching between 5+ AI CLI sessions (Claude Code, Codex CLI, Gemini CLI) by making them visible, scannable, and easy to resume.

## How It Works

```
tr claude "fix auth bug"     # Launch a session via wrapper
tr codex "write API tests"   # Launch another
tr                           # Open the rail TUI
```

The wrapper (`tr <tool> "task"`) opens a new Terminal.app window, runs the AI CLI inside a pty relay, and tracks session lifecycle in SQLite. The rail TUI (`tr` with no args) polls SQLite and renders session cards sorted by urgency.

## V1 Stack

- **Go** with Bubble Tea + Lip Gloss for TUI rendering
- **SQLite** (modernc.org/sqlite, pure Go) for session state
- **osascript** for Terminal.app window focus (Jump) and notifications
- **Wrapper-first** data ingestion — sessions must be launched via `tr` to be tracked

## V1 Features

- Session list sorted by urgency: needs_input > error > running > quiet > done > stale
- Session cards: project, task, status, duration, notes
- Jump: focus the Terminal.app window for a session
- Peek: show last 20 lines of session output (in-memory ring buffer)
- Pin, Archive, manual status override
- Session grouping by project (collapsible headers)
- Fuzzy search (`/` key)
- macOS notifications on `needs_input` transition
- Session notes (`n` key)

## Core Principle

`augment the terminal, do not replace it`

## Docs

- [`DESIGN.md`](./DESIGN.md) — Full design document (source of truth)
- [`docs/UX_PRINCIPLES.md`](./docs/UX_PRINCIPLES.md) — Visual and interaction principles
- [`docs/designs/tui-session-rail.md`](./docs/designs/tui-session-rail.md) — CEO plan with scope expansion decisions
- [`TODOS.md`](./TODOS.md) — Deferred work and future features
