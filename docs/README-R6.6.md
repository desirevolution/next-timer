# R6.6 – TUI interaction and focus

Implements the remaining interaction work from the approved TUI B design (CLI11–12, TUI8–9, K5) on top of R6.5.

- Main focus is independently Auto or pinned by timer ID, across dashboard and fullscreen. Left/right cycle, A restores Auto, F changes only the layout. Own starts pin their acknowledged ID regardless of Enter vs Alt+Enter. Timer navigation within the dashboard remains independent and uses IDs.
- S confirms stop in either layout, E opens the signed time adjustment dialog; P/Space pause/resume, +/- adjust by a minute. W/X are obsolete outside text input. Explicitly launched sessions never switch to a different timer or start others.
- N shows an editable duration/name/shortcut with local/server origin and live validation. Enter starts fullscreen, Alt+Enter dashboard. Up/down browse at most five starts from shared recent history and session-local starts; server history is already deduplicated by configuration. Recalled entries are editable duration/name/origin text (not alarm configuration replay). The pending draft is restored when browsing back down.
- E captures an immutable target ID. Recompute the countdown preview while editing and validate a signed 1s–168h amount, total and positive remaining duration limits before sending only the delta. Nonpositive remaining time causes regular completion. If the target no longer exists or is finished, no other timer is controlled.
- Confirmed main completion shows red for three seconds, then clears the pin and follows Auto. Other observed completions show a transient summary. Dialogs retain their contents; an attached CLI session exits as soon as its original timer is confirmed finished, even while a dialog or help is open. Missing timers are not assumed elapsed.
- No new dependencies, server routes, schema, persistence or migration.

## Verification

Go tests, vet, race tests, module tidy diff, binary builds. Model regression covers focus/pin preservation, history and draft restoration, time preview/validation and immutable target, stop confirmation, completion and input isolation, attached ownership, both languages, adaptive cell budgets (including adjust dialog). Real Linux PTY tests R6.2–R6.6 include live SSE/REST fallback, offline handling, external starts, adjustment with server state verification, local start/history, and termination in help.

Physical terminal display/fonts, Windows, macOS and Docker remain untested. In very small terminals, only part of the contextual help and previews can be shown. Simultaneous completion notices report transitions observed in received snapshots; no completion is inferred from missing states or offline zero. No GitHub publication.
