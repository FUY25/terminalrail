# UX Principles

## Design Goal

TerminalRail should feel geeky, light, minimal, and unmistakably terminal
native. It runs as a TUI in its own terminal window, pinned to the left edge
as the "rail."

It should feel closer to a "Stage Manager for AI terminal sessions" than to a
new IDE or desktop shell.

## Core UX Promise

At a glance, the user should be able to answer:

- what sessions exist
- what each one is doing
- which one deserves attention
- which one can leave the active set

## Interaction Model

The default product shape is a TUI running in a dedicated terminal window,
pinned to the left edge of the screen. The rail is always visible as a
persistent session memory layer.

## Information Hierarchy

Each card should prioritize the information needed for rapid recognition:

1. project
2. task
3. status
4. last active

Secondary metadata, such as branch or terminal adapter name, should not appear
in the compact view unless later user testing proves they materially improve
recognition.

## Card Language

Card text should be concise and stable.

Good card labels:

- "terminalrail"
- "Write MVP docs"
- "waiting"
- "6m ago"

Bad card labels:

- full prompts
- noisy system details
- changing summaries every few seconds
- implementation jargon that weakens scanability

## Action Model

V1 actions:

- Jump
- Peek
- Pin
- Archive

These actions are intentionally narrow.

The rail manages attention and relevance. The terminal manages execution.

This is why V1 does not expose a `Kill` action. A right-click menu or detail
view may provide advisory copy such as:

- "Open session to stop running work"
- "Likely safe to close after review"

## Status Semantics

Statuses should be understandable without tool-specific knowledge:

- `running`: work is actively progressing
- `needs_input`: the session likely needs user input (highest urgency)
- `quiet`: no clear recent activity but process alive
- `done`: the task appears complete
- `error`: the session encountered a failure
- `stale`: not recently active and likely not part of the active working set

The UI should avoid overclaiming certainty. If a status is inferred rather than
explicit, the design should reflect that by remaining conservative.

## Visual Direction

The rail should feel compact and intentional, not dashboard-heavy.

Desired qualities:

- high legibility
- compact cards
- strong scanning rhythm
- restrained use of color
- terminal-adjacent styling rather than generic productivity-app styling

The UI should earn permanence by staying quiet. If the rail feels visually loud,
users will collapse it and never build a habit around it.

## Motion and Responsiveness

Animation should support orientation, not decoration.

Good motion:

- fast reveal and collapse
- clear focus transition on Jump
- subtle recency/status updates

Bad motion:

- slow panel slides
- decorative animation on every status change
- anything that makes the rail feel heavier than the terminal itself

## Error Handling

If metadata is incomplete, the UX should degrade gracefully:

- show project if task is missing
- show "Unknown task" rather than blank space
- show "Last active unavailable" rather than hiding the field entirely

The user should never wonder whether the app is broken or merely missing a
signal.
