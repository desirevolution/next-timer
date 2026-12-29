# R5.6 – Web acceptance

Based on R5.5. No new runtime dependency, server API or server data migration. PWA cache revision v53.

## Findings and corrections

- Concurrent local starts, timer controls, completion/cleanup, favorites and recent-history writes could overwrite changes from stale tabs. Reuse the alarm coordination gate (Web Locks, IndexedDB fallback), reload the latest data inside each synchronous critical section, and serialize read/modify/write. The existing limit of 100 stored local timers is now explicit at start rather than silently dropping an older item on reload. Expired retained entries can be cleaned before starting a timer. Backup import uses the same timer validation as reload and rejects duplicate IDs and invalid durations/timestamps. Backup restore uses the per-store gates but is not a transaction across all storage keys.
- Complete dynamic German/English labels for favorites, groups, timer origin/status and alarm titles; refresh the UI on language and shared alarm defaults changes in another tab. Preserve user-supplied names. Add a JavaScript syntax check to the existing lightweight markup test.
- The service worker retains the active cached shell when an online navigation sees a newer asset revision before the user approves an update. Proxy/login HTML still passes through. If another tab activates an update, the current tab retains its draft and offers an explicit reload. Repair removes only the installation's cache (including legacy root caches where applicable), not other scopes or local data.

## Verification

- Go: `go test ./...`, `go vet ./...`, `go build ./cmd/...`.
- Node: all `scripts/test-*.mjs` and `scripts/test-*.cjs`; static manifest, release version and markup checks.
- Native Chromium: `CHROMIUM_PATH=/path/to/chromium python3 scripts/test-r56-browser.py` (Playwright and Go required). Real HTTP on a subpath, concurrent starts/history/favorites across two tabs, DE/EN at 320/375/390/430/768/1440 px, long labels and 44px sorting targets, real waiting/activated service worker update, draft retained until explicit reload, offline navigation and local start, scoped repair. Real Go API/SSE on two tabs, start/pause, alarm acknowledgement, offline local start after real server disconnect, server restart and reconnection. Active server timers intentionally do not persist across server restarts; local timer stays local.

## Boundaries

Browser-local coordination guarantees require current participating tabs in the same origin/storage partition where shared storage and Web Locks or IndexedDB work. Old/new mixed versions and unavailable coordination remain best-effort; browser storage failures can prevent persistence. Backup restores span multiple keys and are not atomic. Real OS sound/notification delivery, physical mobile devices, Docker and a direct upgrade from every older release were not tested. No GitHub publication.
