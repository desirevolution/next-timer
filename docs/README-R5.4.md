# R5.4 – Screen Wake Lock and fullscreen focus

Based on R5.3, implementing F7 and F8 from specification R5–R7 v1.2.

- The sun button toggles a browser-local preference (off by default). It is hidden where the Screen Wake Lock API is unavailable. The preference is separate from timer settings, the server and standalone backups. A visible page requests a screen lock only while at least one timer is running, even if the selected timer is paused. The status distinguishes requested, acquired, denied/revoked and waiting.
- Hiding or leaving the page, pausing/stopping the final running timer, or disabling the preference releases the lock. Visibility, page restoration and new running transitions can request it again. A late successful request is released if no longer needed. Rejection or browser revocation does not cause an automatic retry loop; a later transition or explicit off/on can retry. The browser/OS may refuse or revoke the lock; no guarantee against sleep or background suspension. The API normally requires a secure context (HTTPS or localhost).
- F or the expand button switches the existing main timer to the focused layout and attempts document fullscreen. If unsupported or refused, the same view works in the browser window. Escape, F, the collapse button or browser fullscreen exit returns to the dashboard. N returns to quick entry. When no active timer remains, return to the dashboard so the repeat action and new entry are available.
- Name, large clock, adjustment dialog, progress, timer switching, auto/pin, pause/resume, stop and wake lock remain available; entry and favorites are hidden. Completion banners and acknowledgement, connection failure, and native dialogs remain usable. Fullscreen and wake lock do not depend on each other.
- No changes to server routes, timer data, backup structure, or runtime dependencies. PWA cache revision v51 includes the display module.

## Regression

Build the standalone edition using `python3 scripts/build-static.py --version dev-v51` and run `python3 scripts/test-r54-browser.py` with Chromium and Playwright installed. The test exercises 320, 375, 390, 430, 768 and 1440 CSS pixels plus landscape, mock wake-lock lifecycle and errors, real Chromium fullscreen exit, server snapshots, alarms and translated controls. Actual hardware wake behavior depends on the OS and browser; headless testing does not verify physical display sleep.
