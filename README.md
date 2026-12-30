# NextTimer

Countdown timers with a web app, terminal client and optional AWTRIX NG display. Run several timers, group favorites and control server timers through the REST API. A standalone PWA runs entirely in the browser.

## Quick start

```sh
cp .env.example .env
docker compose up -d
```

Open <http://127.0.0.1:8080>. The Compose file uses `ghcr.io/desirevolution/next-timer:latest` and persists favorites and timer history in a Docker volume. To build locally instead:

```sh
docker compose -f compose.dev.yaml up -d --build
```

Don't start both Compose variants at once; they share the same port and volume. Set `NEXTTIMER_BIND_ADDRESS` and `NEXTTIMER_PORT` in `.env` if needed.

## Web app and standalone

Enter `5m Kaffee`, `1h30m Workshop` or `#1` (an assigned favorite). Server favorites are shared; **Browser only** timers stay on the current device and don't trigger server integrations. NextTimer Local is a standalone, installable PWA with browser-local timers, favorites and JSON backup. Build it with:

```sh
python3 scripts/build-static.py --output dist/static --version dev
```

Host the generated `dist/static/` directory on any static web server. GitHub Pages is deployed only when a **regular GitHub Release** is published (not on pushes or pre-releases). Release builds show their tag beside the app name; development builds show their build label.

The main display follows the next expiring timer unless you select another. Paused timers stay selectable; stop and delete actions ask for confirmation in the UI. Favorites can be reordered in edit mode by dragging their handles or using the arrow keys on a focused handle. Assign optional unique shortcut numbers `#1`–`#0` in the favorite editor.

| Key | Action |
| --- | --- |
| `Enter` in input | Start a new timer or numbered favorite |
| `N` | Focus timer input |
| `Esc` | Close a dialog/menu or fullscreen; otherwise clear input or leave focus |
| `←` / `→` | Switch displayed timer and pin it (outside forms/dialogs) |
| `A` | Return to automatic timer selection |
| `F` | Toggle fullscreen focus view |
| `P` / `S` | Pause/resume or confirm stop of displayed timer |
| `R` | Repeat the last expired or stopped timer |
| `?` | Shortcut help |

The clock icon in the input opens the last **five distinct started configurations**; selecting one repeats it immediately. `↑`/`↓` navigate that history in an empty focused input. Separately, `R` repeats the **most recently expired or stopped** timer, server-wide for server timers. The repeat button appears in the empty main timer area. Completion history survives server restarts; active server timers do not.

**Sound:** Settings → Progress sounds has separate optional progress cues (25/50/75%) and last-ten-seconds ticking, one volume slider, and previews. Progress cues require a configurable minimum duration of 1, 2, 5 or 10 minutes. Sound preferences are per browser, off by default, and excluded from backups. The final alarm is separate. Updated tabs in the same browser origin coordinate alarm cycles and acknowledgements; Web Locks or IndexedDB and shared browser storage are required for reliable deduplication. Background audio depends on the browser; the terminal client is silent for progress cues. Language can be switched between Automatic, Deutsch and English in Settings. The sun button requests Screen Wake Lock when supported (normally HTTPS or localhost); the preference is browser-local and the lock is released when no timer is running or the app is hidden.

## REST API

The server API is usable from Node-RED or `curl` over a trusted internal network. There is **no built-in authentication**; protect externally reachable instances using a reverse proxy and access controls.

### Quick entry

`POST /api/timers/quick` accepts the same timer syntax as the web input, including server-side numbered favorites. Both content types work:

```sh
# Text body
curl -i -X POST http://localhost:8080/api/timers/quick \
  -H 'Content-Type: text/plain' --data-binary '5m Kaffee'

# JSON body (only a string field named "input")
curl -i -X POST http://localhost:8080/api/timers/quick \
  -H 'Content-Type: application/json' -d '{"input":"#1"}'
```

Success returns `201 Created` with the existing timer object (including `id`). Each request starts a new timer; **there is no automatic retry or duplicate protection**. `#1`–`#0` resolve only server-side favorites; browser-only favorites and Standalone data aren't accessible to REST. Normal timers use the existing server defaults, numbered favorites use their stored options.

### Stop the next running timer

```sh
curl -i -X POST http://localhost:8080/api/timers/next/stop
```

Stops the **soonest-expiring running server timer**, ignoring paused timers and any timer that has already expired. Expirations are applied first; target selection and stop are atomic. This does **not** target a timer manually selected in a browser. Returns `200 OK` with the stopped timer object, or `204 No Content` when nothing is running. As with the existing ID-based stop endpoint, the returned object's `status` reflects its last state *before* removal. To stop a particular timer instead, use its ID.

### Other useful endpoints

| Method | Path | Purpose |
| --- | --- | --- |
| `POST` | `/api/timers` | Start with JSON `name`, `duration`, or `template_id` and options |
| `POST` | `/api/timers/{id}/pause` | Pause a specific timer |
| `POST` | `/api/timers/{id}/resume` | Resume a specific timer |
| `POST` | `/api/timers/{id}/stop` | Stop a specific timer |
| `POST` | `/api/timers/{id}/adjust` | Adjust with JSON `{"delta":"-1m"}` |
| `POST` | `/api/repeat` | Repeat last finished server timer |
| `GET` | `/api/state` | Snapshot (including `focus_id`, timers, favorites, history) |
| `GET` | `/api/events` | Server-sent state events (SSE) |

Favorites and group management also have `/api/templates` and `/api/groups` routes. For quick-entry errors, the API responds with JSON `{"code":"...","error":"..."}`: `422` for invalid input, `404 FAVORITE_NOT_FOUND` for an unassigned/server-inaccessible `#` number, `415` for unsupported content types, and `413` for oversized bodies. Other existing API endpoints retain their response formats.

### Node-RED example

Use an **Inject → Function → HTTP Request → Debug** flow. In the Function node:

```javascript
msg.method = 'POST';
msg.url = 'http://nexttimer:8080/api/timers/quick';
msg.headers = {'Content-Type': 'text/plain'};
msg.payload = '5m Kaffee';
return msg;
```

Set the HTTP Request node to take its method and URL from `msg.method` and `msg.url`, and parse the JSON response. To stop the next timer, send `POST` to `http://nexttimer:8080/api/timers/next/stop` with no body. Use the returned timer `id` and `/api/timers/{id}/stop` when targeting a specific timer. The hostname `nexttimer` works when Node-RED shares the Docker network; otherwise use an internally reachable address. Sequence requests in Node-RED if their order matters.

## Terminal client

Download `nexttimer` from [GitHub Releases](https://github.com/desirevolution/next-timer/releases) or build it from source. Configure the server once with `nexttimer config set-url http://127.0.0.1:8080` (or use `TIMER_URL` / `--url`).

```sh
nexttimer                         # Interactive TUI
nexttimer 10m "Coffee"            # Start with full-screen timer
nexttimer start "Pomodoro"        # Start a saved favorite
nexttimer 1h 30m Workshop         # Multi-part duration
nexttimer --detach '#3'           # Start assigned shortcut
nexttimer start '#0'              # Start assigned shortcut with full-screen timer
nexttimer -2m a7k3                # Subtract from a timer by unique ID prefix
nexttimer add -2m a7k3            # Equivalent explicit adjustment
nexttimer --detach repeat         # Repeat the last completed or stopped server timer
nexttimer stop-next               # Atomically stop the next running server timer
nexttimer ls                      # List timers
nexttimer watch                   # Watch the next server timer in the TUI
nexttimer watch --compact         # One-line live countdown
nexttimer --lang en watch --compact a7k3 # Watch a particular timer, in English
nexttimer --detach 10m "Coffee"   # Start on server and exit
nexttimer --keep-running 10m      # Keep running after leaving the TUI
nexttimer --local 5m "Break"      # Client-only timer
```

The CLI, TUI new-timer input and REST quick input share the same duration/name syntax: h, m, s and ms, optional decimal values with a leading digit, optional name up to 80 Unicode characters, and 1s–168h bounds. Use quotes around a complete shortcut argument in a shell. Number keys (including 0) in the TUI and `#1`–`#0` in the input refer only to explicitly assigned favorite shortcuts, never the displayed row. Unassigned favorites remain accessible by selection, exact ID or unique name. The TUI's Alt+number and Alt+Enter keep the overview open.

Direct CLI full-screen timers (including `repeat`) stop on exit unless `--keep-running` is set; `--detach` doesn't open the TUI. Press `r` in the TUI to repeat the last completed timer (server-wide or current local session).

### Timer IDs and local mode

Server timer IDs are opaque random strings (16 lowercase Base32 characters). A short unique ID prefix can be used in the CLI; scripts should use the full ID returned by the API. IDs are no longer sequential. Timer selectors accept full IDs, unique ID prefixes or unique names; `#1` is not a timer selector and a naked digit is never a row index. Delete favorites by full ID or unique name only. The `favorites` command displays the configured shortcut, independent of ordering. `stop-next` succeeds without output even when no running timer exists (HTTP 204); paused timers are ignored. Favorite IDs and persisted files are unchanged.

`--local` opens a local dashboard or starts an explicit duration only. Commands accessing server favorites or server timers are rejected without a network request. In a connected dashboard, browser-only favorites can still be started locally. Exiting a directly started server timer session attempts to stop only its own timer, provided the server state is reachable. If unreachable, the CLI reports that the timer may still be running. `resume` without a selector resumes the only paused timer; if there are several, specify an ID.

### Adaptive terminal dashboard

The dashboard uses a borderless layout with a countdown on the left and other timers and grouped favorites on the right when the terminal is at least 72 columns wide and has enough rows. Narrow windows stack the sections. The display calculates its available cells before choosing the clock size; small windows use a text clock. Running timers sort by remaining time, paused timers follow; if all are paused, the oldest paused timer is displayed in the dashboard. Compact Watch still tracks running timers only automatically.

Favorites are grouped in web order, ungrouped entries last. Tab switches lists; up/down or j/k select entries (including favorites without a shortcut). Enter starts the selected favorite or opens the selected timer. Help (`?`) scrolls with up/down, j/k, Home/End or Page Up/Down. Escape closes the help. The client follows terminal background information when available; NO_COLOR disables explicit colors. Error messages appear above the key hints and clear after six seconds.

The interactive main timer has two focus modes: **Auto** follows the shortest running timer (or the oldest paused timer); **Pinned** keeps the chosen timer, even when a shorter timer starts elsewhere. Left/right cycle and pin, `a` restores Auto, and `f` toggles dashboard/fullscreen without changing focus. Starting a timer from a favorite or the new-timer dialog pins it; Alt+Enter or Alt+number starts it in the dashboard. Press `s` to confirm stopping, `p` or Space to pause/resume, `e` to preview a signed adjustment such as `+30s` or `-2m` and Enter to apply it, or +/- for a direct one-minute adjustment. W/X no longer have global actions.

Press `n` for the centered new-timer dialog with live name, duration and origin validation. Up/down recall up to five recent starts from the server's existing recent list and this client's local history; returning down past the newest entry restores the draft. History recalls the duration/name and origin as editable input, not a favorite's alarm settings. An unchanged recalled entry preserves its original duration/name even when its name starts with a duration-like token; edited text uses the regular input syntax. Bracketed terminal paste is accepted in the input dialogs only. Escape cancels either dialog without a write. The adjustment/stop dialogs act on the ID captured at opening, not on a newly selected timer.

After confirmed elapsed completion, the main timer displays a three-second finished state and then returns to Auto; other completions appear in a transient summary without closing an input dialog. Attached CLI sessions remain bound to their own timer in every view and exit promptly when it finishes. Server-side automatic focus and compact Watch behavior are unchanged. Finished local entries are retained for 30 seconds; the latest completed timer remains available for repeat in local-only mode. Small terminals prioritize the active countdown, selection or editor over decorative borders.

### Language and compact watch

The terminal client uses the system locale in this order: `LC_ALL`, `LC_MESSAGES`, `LANG`. German locales use German; other or unset locales fall back to English. Override with `nexttimer --lang de …` or `nexttimer --lang en …` (before the command). Command names, flags, timer names, favorite groups and API values are unchanged. Human-readable list headers and status words follow the chosen language; use an explicit language when consuming text output in scripts. No JSON/NDJSON watch format is provided. Known server errors are translated for the client; operating-system errors and unknown upstream diagnostics may retain their original wording.

`watch --compact [ID|Name]` updates a single line in a terminal and adapts to its width, without opening the alternate screen. When output is redirected, `watch` automatically uses compact mode with distinct newline-separated observations, no ANSI codes and no terminal-width truncation. Without a selector, compact watch follows the next running timer only (paused timers are ignored); a selected timer remains fixed by its resolved ID, even when paused. Closing watch does not stop timers.

### Live connection and offline mode

The interactive TUI and compact `watch` use the same live server state via SSE. If the event stream is unavailable, the client tries REST immediately and then every five seconds, while periodically reconnecting SSE. Polling stops once a fresh SSE snapshot arrives. Connection status is shown in the terminal.

When neither transport works, the last known server state remains visible. Server timer controls and remote starts are blocked until connectivity returns; no writes are queued or replayed. A remote countdown reaching zero offline is not proof of completion. Local timers use the client's own clock and remain usable, including explicit local starts (prefix the TUI input with `!`). The `--local` mode makes no server requests. A silent stream may take up to 35 seconds to be detected as disconnected.

## Configuration and build

See [`.env.example`](.env.example) for all Docker settings. Main options:

| Variable | Purpose |
| --- | --- |
| `NEXTTIMER_BIND_ADDRESS` / `NEXTTIMER_PORT` | Published host address and port (default localhost:8080) |
| `TIMER_DATA` | Path for favorites and persistent completion/history files (server setting) |
| `TIMER_FINISHED_TTL` | How long expired server timers remain visible |
| `AWTRIX_URL` | Optional AWTRIX NG integration |
| `AWTRIX_FINISH_EFFECT` | Effect displayed when a timer expires |
| `TIMER_ALARM_WEBHOOK_URL` | Optional POST webhook for `timer.finished` |
| `TIMER_ALARM_WEBHOOK_BODY` | Send JSON payload (default `true`); `false` sends an empty POST |

AWTRIX and webhook are disabled when their URLs are empty. The webhook fires for regular expiry, not manual stop. To build binaries, use **Go 1.26+**:

```sh
go test ./...
go build -o nexttimer-server ./cmd/nexttimer-server
go build -o nexttimer ./cmd/nexttimer
```

Or build Linux AMD64/ARM64 binaries with `./scripts/build-binaries-docker.sh`.

### Alarm webhook delivery

By default, the webhook sends a JSON body containing the event, event ID, timestamp and timer. Set `TIMER_ALARM_WEBHOOK_BODY=false` to send a POST without a request body or Content-Type header. This does not disable the webhook or change when it fires. For a standalone server, the equivalent settings are `"alarm_webhook_body": false` in config.json or `nexttimer-server serve --alarm-webhook-body=false`.

Each configured webhook processes completed timers in order, independently of UI updates. A slow endpoint can have one request in flight and 64 alarms waiting in memory. When full, the queue keeps pending alarms and logs the dropped incoming alarm with its timer ID and finish time. Each POST has a four-second timeout. Failed requests are logged without automatic retries. Shutdown or restart can discard outstanding alarms.

## About this project

This project was built with AI assistance. I'm a lazy dev.

## License

[MIT](LICENSE).
