# R6.2 – Shared input and direct CLI commands

Based on R5.6 (R6.1 was implemented before R5). Implements CLI 5–6 and K2 from the R5–R7 v1.2 specification. No new dependencies, configuration, migrations or routes.

## Changes

- Pure quick-input parsing now lives in internal/protocol, shared by server, CLI and the TUI new-timer dialog. Browser/Go share 38 fixture cases, including whitespace, 80/81 Unicode characters, milliseconds, 168 hours and shortcut zero. Structured REST durations retain their existing Go syntax; quick starts now use the common h/m/s/ms grammar with leading digits (e.g. 0.5h, not .5h), names of at most 80 characters and millisecond rounding. Multi-part CLI starts, including run and favorite add, use the same duration/name parsing. A duration-like token immediately following the duration is part of the duration, as in the web input.
- Direct duration, run, start and repeat share one exit/options path. No interactive terminal requires --detach before a write; --keep-running and --detach are mutually exclusive. Repeat calls the existing endpoint once, owns only the returned timer, and follows the R6.1 cleanup contract. stop-next calls the atomic server endpoint once, with no pre-selection; 204 is successful and silent.
- A leading negative numeric delta is treated as a command after global flags, including when a URL was specified. `nexttimer -2m ID` and `nexttimer add -2m ID` resolve the same unique ID prefix and POST one adjustment. Invalid amounts and reserved positional selectors cause no write.
- No positional IDs or shortcut fallback. Timer list no longer shows misleading row numbers. Favorites display actual assigned shortcuts, and direct `'#3'`, `start '#0'`, number keys, Alt+number and TUI dialog # input use only these assignments. Unassigned entries remain accessible by selection, ID or unique name. Deleting a favorite by # is rejected. Detached shortcuts use the atomic quick endpoint without a preliminary state request. Attached starts retain client-only favorites and their process-local lifetime; a detached client-only shortcut is rejected by the server.
- Bubble Tea String() can hide Alt/Ctrl when an event contains printable Text. Modified commands use Keystroke() so Alt+digit keeps the dashboard and Ctrl+C remains a command. Text input continues using Text.

## Verification

- go test ./..., go vet ./..., go test -race ./..., go build ./cmd/...
- node scripts/test-quick-timer.mjs (38 shared input cases).
- python3 scripts/test-r62-cli.py (Linux PTY, both real compiled binaries): reorder, actual favorite shortcuts including zero, client-only/unassigned rejection, two negative delta forms, multi-part duration, 204, pause exclusion, repeat, default cleanup and keep-running.
- TUI model tests include assigned and unassigned shortcuts, Alt+digit carrying Text, dialog input, local isolation and existing exit/layout tests.

## Scope

The current TUI layout is retained; the final adaptive layout and F/S key redesign are R6.5/R6.6. SSE, fault-tolerant offline mode and time synchronization are R6.3; compact watch and complete DE/EN localization are R6.4. No automatic retry of writes has been added. Linux PTY tested; physical terminal emulator variation, Windows/macOS and Docker remain untested. No GitHub publication.
