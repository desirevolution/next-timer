# R5.3 – Settings and favorite editing

Based on R5.2, implementing U8 and U9 of specification R5–R7 v1.2.

- Four independent, native settings disclosures: General, Timer alarm, Progress sounds, Data and application. General starts open. The others start collapsed and retain their open state while the app remains loaded.
- General includes language, keyboard help, and version in both editions. Alarm and progress preferences retain their existing storage and audio behavior.
- Standalone backup/restore and the edition-specific PWA repair link live under Data and application. Import is a keyboard-accessible button; validation and completion status are visible inside the dialog. Server edition does not show standalone backup operations.
- The existing single edit mode retains group actions, direct edit/delete, drag handle and Done. Focused drag handles support arrow-key moves within a group, including on mobile with a physical keyboard. Pointer dragging still works. Group moves and favorite moves do not change assigned shortcuts.
- Order saves are serialized; failed or stale requests reconcile the optimistic DOM ordering with authoritative state. Focus returns to the corresponding existing action after reorder, rename or edit.
- PWA cache revision v50. No changes to API routes, persistence formats or runtime dependencies.

Build the standalone edition using `python3 scripts/build-static.py --version dev-v50` and run `python3 scripts/test-r53-browser.py` with Chromium and Playwright installed.
