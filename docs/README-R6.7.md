# R6.7 – TUI stabilization and performance

Based on R6.6 (commit 61b49ec). No new dependencies, server routes, schema, persisted settings, keyboard shortcuts or migration.

## Fixes and simplifications

- Compare running timers by normalized actual deadline, not the clamped countdown: overdue timers retain their true expiry order. Dashboard auto-selection scans once without allocating a sorted list; local merge shares the ordering comparison. Paused fallback is unchanged.
- Aggregate other completion notices within the existing six-second message window, including separate SSE events, and clear inactive list selections during local updates as well as remote snapshots.
- After a successful stop, suppress buffered snapshots that still contain the stopped ID until a snapshot confirms absence. Do not send further actions for an ID with a stop already pending. A missing local store cannot send a local timer ID to the server.
- Parse/resolve/validate start input through one plan shared between live preview and confirmation. Favorite starts use the same execution path. Drop obsolete internal start functions, unused success-message fields and unused TUI wrappers.
- Store structured recent entries in the dialog; an unchanged recall preserves the original duration/name/origin, including names that start with a duration token. Edited entries are parsed using the existing syntax. History still recalls text settings rather than advanced alarm settings.
- Accept bracketed paste only in the two editors; control characters are converted to spaces, and paste outside an editor does not invoke shortcuts.
- Finished local timers are cleaned up after a 30-second retention window; the last completion record and running/paused timers stay available. This is process-local retention, not a server TTL change.
- Reuse immutable rasterized clock glyphs for the most recent layout size. The cache holds at most 10 digits and one colon; changing the layout replaces the cache. Glyph appearance and refresh cadence remain unchanged.
- At small terminal heights omit dialog borders, prioritize editor/preview and keep a minimal clock plus the selected panel when space allows. Attached dashboard lists no longer advertise selectable favorites/timers. The user can still use the full keyboard help.

## Measured performance

Go renderer benchmark, Linux amd64 / AMD EPYC 9V74, same Go toolchain; median of three 250 ms samples, fixed terminal dimensions and representative running/paused timers plus grouped favorites. Warm repeated renders:

| View | R6.6 ns/frame | R6.7 ns/frame | R6.6 B/frame | R6.7 B/frame | R6.6 allocs | R6.7 allocs |
|---|---:|---:|---:|---:|---:|---:|
| Dashboard, 120×32 | 3,813,034 | 686,275 | 80,352 | 38,992 | 676 | 368 |
| Fullscreen, 160×45 | 19,273,095 | 1,839,846 | 157,100 | 97,640 | 1,144 | 396 |

Actual local fullscreen PTY process, 160×45, NO_COLOR, two-second warm-up then approximately ten seconds sampled per binary on the same host:

| Metric | R6.6 | R6.7 |
|---|---:|---:|
| CPU (% of one logical core) | 9.26% | 4.40% |
| Median RSS (MiB) | 16.98 | 16.90 |
| Maximum sampled RSS (MiB) | 17.09 | 17.31 |

The renderer benchmark measures repeated renders, not resize cost or end-to-end responsiveness. The process measurement is a short single-run observation; RSS is process-resident memory, not allocated bytes per frame or peak heap. These are environment-specific measurements, not guaranteed target-device results. Runtime measurement included the performance changes; subsequent input-history-only cleanup does not change rendering of the benchmarked fullscreen timer.

Reproduce current renderer benchmark:
```sh
go test ./internal/client -run '^$' -bench '^BenchmarkTUIFrame$' -benchmem -count=3 -benchtime=250ms
```

For actual process measurement, build both versions and run:
```sh
python3 scripts/benchmark-tui.py /tmp/r66/nexttimer /tmp/r67/nexttimer --seconds 10
```

## Verification

Go tests, vet, race tests, module tidy diff, binary builds, patch clean application and archive parity. Regression coverage includes simultaneous/separate observed completion events, snapshot replay after stop, local retention and repeat, history name ambiguity, paste, compact layout, glyph cache limits, local control fail-closed. Prior real Linux CLI/PTY tests R6.2 through R6.6 (including bracketed paste in R6.6 acceptance) pass.

Physical terminal fonts, Windows, macOS and Docker remain untested. Very small terminal sizes cannot show all information simultaneously; transient completion summaries may be truncated by available width. Completion events not contained in any received snapshot cannot be reconstructed. R7.0 project-wide review remains separate; no GitHub publication.
