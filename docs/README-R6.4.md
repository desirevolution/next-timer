# R6.4 – Compact Watch and client localization

Based on R6.3. Implements CLI 8, CLI 10 and C7 in the R5–R7 v1.2 specification.

- Compact Watch is one terminal line rather than a separate full-screen renderer. Redirection automatically selects compact mode, writes only changed newline-delimited observations, and emits no color or cursor control codes. Actual terminal width is measured on render (including resize); only changed frames are written. Wide characters are measured in cells and user names cannot inject control codes into compact output. Narrow terminals shorten low-priority labels and names. At very small widths, not all information may fit.
- Automatic watch chooses running timers only, ordered by deadline, creation time and ID. An explicit selector resolves once, retains the full ID including for a paused timer, and never switches to a different timer when the original disappears. Unknown/ambiguous selectors fail. Offline zero is pending, not confirmed completion. Closing watch never sends a stop.
- Client language selection uses LC_ALL, LC_MESSAGES, LANG, in that order; German locales select German and other/unset locales English. Explicit --lang de/en takes precedence when specified before the command. Help works even with an invalid configuration. CLI output, help, status, TUI dialogs and known error messages are localized. Command/flag names, user-provided data, REST formats and server behavior are unchanged. Unknown upstream or OS errors may retain original wording; the server's own logs and help are not part of this phase.
- Text output is not a machine protocol. List headers/status and the default group label follow language, while IDs and command tokens remain stable. Existing scripts that parse German human-readable output can use --lang de.
- No new third-party dependencies. The existing Charm terminal and ANSI libraries are now direct dependencies; the two handwritten platform-specific terminal detectors are replaced by their shared implementation.
- No additional settings, persistence, API routes, JSON or NDJSON watch modes.

## Verification

Go tests, Go vet, race tests, module tidy check, both binary builds. Linux real binaries: scripts/test-r62-cli.py, scripts/test-r63-cli.py, scripts/test-r64-cli.py. The new tests cover DE/EN selection, unsupported locales, flag precedence, localized errors, pipe and PTY output, resize with wide names, no duplicate paused frame, fixed-ID selection, automatic running-only selection, missing timer and the English local TUI. Unit tests cover very narrow widths, control characters, clock/status and offline pending state.

Windows/macOS, physical terminal emulators and Docker remain untested. The adaptive full TUI layout (including clipped help or translated footers at very small sizes) is R6.5; R6.6 handles key mappings, dialogs and focus rules.

No GitHub publication.
