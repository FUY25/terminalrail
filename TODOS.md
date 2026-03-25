# TODOS

## Deferred Features (from CEO Review)

### P1 — Inline Decision Rendering
When a session hits `needs_input`, show the actual prompt/question in the rail card. User types the answer directly in the rail and it pipes back through the pty. Eliminates context switching entirely.
- **Effort:** M (human: ~1 week / CC: ~30 min)
- **Depends on:** Proven pty relay + higher status detection confidence
- **Source:** CEO Review Expansion #1

### P2 — Cross-Session Conflict Awareness
When two sessions work in the same repo, detect if they're modifying the same files. Show a warning badge on conflicting session cards.
- **Effort:** M (human: ~1 week / CC: ~30 min)
- **Depends on:** File-level tracking in wrapper (inotify/fsevents or git status polling)
- **Source:** CEO Review Expansion #3

### P2 — Passive Hook/Log Ingestion (V2)
Discover and track sessions not launched via the `tr` wrapper. Watch AI CLI hook files and logs for session events. Secondary data source alongside wrapper.
- **Depends on:** V1 wrapper proven stable
- **Source:** DESIGN.md Premise #3

## Operational TODOs

### P1 — Update Stale Repo Docs
~~README.md, ARCHITECTURE.md, PRODUCT_BRIEF.md need alignment with DESIGN.md.~~
Done — README.md updated, ARCHITECTURE.md and PRODUCT_BRIEF.md deleted (content merged into DESIGN.md).

### P2 — PID Reuse Protection
Store `start_time` (process creation timestamp) alongside PID in SQLite. Compare during PID reconciliation to prevent mislabeling sessions after wrapper crash.
- **Effort:** S (human: 2 hours / CC: 10 min)
- **Source:** Codex outside voice finding #7

## Future Considerations (not planned)

- Session orchestration (`tr plan` — task decomposition into sub-session DAGs)
- Auto-archive on done (sessions in `done` for 10+ min auto-move to archive)
- Homebrew distribution (`brew install terminalrail`)
- Cross-platform support (Linux — architecture supports it)
- Intelligent triage (learn user patterns for auto-sorting)
- Fleet metrics (session count, error rate, productivity patterns)
