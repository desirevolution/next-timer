# R6.7.1 – Time-adjustment dialog focus ring

Based on R6.7. The full-width signed time-adjustment input and preset buttons use a focus outline that extended beyond the edges of the scrollable dialog body and was clipped. The adjustment dialog now reserves 6 px of internal space and scroll padding for focus, uses a 1 px outline offset within the scroll body, and avoids a permanent scrollbar gutter. The visible keyboard focus indication remains enabled. No timer behavior, API, or data format changes.

Bump the PWA shell/asset revision from v53 to v54 to ensure the installed app receives the corrected stylesheet through the existing update-confirmation flow. Static builds continue tagging assets with their build version.

The browser regression in `scripts/test-r52-browser.py` checks focus-outline clearance on every edge at six widths, including the shortened mobile dialog viewport. This visual regression could not be executed in the current environment because the local Chromium executable is unavailable and the remote browser could not reach the local test server. Markup, standalone manifest and release builds, all seven JS module test scripts, and PWA-worker tests passed; the browser test was syntax-checked only.
