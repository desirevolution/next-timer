# R5.1 – Web shell

Changes are based on R6.1 and cover U3–U6 and U10 of specification R5–R7 v1.2.

- Inline SVG symbol sprite in the shared HTML; selected Lucide 1.8.0 icons, license at `internal/server/ui/icons/LUCIDE-LICENSE.txt`. No new runtime dependency.
- Mobile header (up to 600 CSS px) moves version and keyboard help to Settings. The connection status remains announced and is visible as text while connecting or reconnecting.
- At 360 CSS px and below, favorite actions and quick start use accessible icon-only buttons. Preset durations remain visible. The custom options indicator describes active per-start options.
- Idle timer region is absent without a completion; otherwise it contains just the repeat control. The paused timer remains active.
- PWA cache revision v48; static builds continue to substitute their build revision.

Responsive browser regression: `python3 scripts/test-r51-browser.py` after building the standalone edition with `python3 scripts/build-static.py --version dev-v48`. Existing browser tests use the same local build.
