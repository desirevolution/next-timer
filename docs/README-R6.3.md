# R6.3 – Shared live connection and offline handling

Based on R6.2. Implements CLI 2–4 and C3–C4 from the R5–R7 v1.2 specification.

- TUI and compact watch share a single state source using the existing GET /api/events SSE endpoint.
- No periodic REST requests while SSE is healthy. If SSE fails, request REST immediately, then every five seconds; retry SSE independently every five seconds.
- A fresh SSE snapshot takes precedence over a concurrent REST response. Pending polling is cancelled; connection workers are stopped when the client exits.
- Initial SSE snapshot timeout: four seconds. Stream inactivity timeout: 35 seconds; the server's 15-second heartbeat keeps it alive. Reconnecting proxies should allow streaming without buffering or a shorter idle timeout.
- When REST also fails, preserve the last server snapshot, show offline status, and block new server actions without replaying them later. An estimated zero without server confirmation is not a completion. A missing remote timer is not assumed to be finished.
- Local timers remain independent, use the local monotonic deadline, and are not affected by server clock skew. Explicit local starts and controls remain usable offline; no implicit local fallback.
- --local has no server traffic. Direct, non-watch CLI commands still use REST.
- No new dependencies, configuration, API routes or persistent data changes.

## Verification

Go unit, transport, model and race tests; go vet; real binary Linux PTY tests (scripts/test-r62-cli.py and scripts/test-r63-cli.py). The R6.3 test uses a controllable network proxy for SSE-only failure and service unavailability, without terminating the upstream server. Windows, macOS, physical terminal rendering and Docker are not covered.

## Next stages

R6.4: compact output and DE/EN localization. R6.5: adaptive layout. R6.6: keyboard and focus.
