# R5.2 – Timer selection and controls

Based on R5.1, implementing U1, U2, U7, F4 and K4 from specification R5–R7 v1.2.

- Other timers are placed before favorites and only shown when at least two active timers exist. The list opens when it first becomes nonempty and respects manual collapse.
- Auto selects the earliest running deadline on a common time basis; if none run, it selects the oldest paused timer. Own starts and deliberate navigation pin the selected timer. Pin toggle or A returns to Auto; expiration or stop of the pinned timer returns to Auto as well.
- Each other timer has a combined name/time control for focusing it, direct pause/resume and stop, and a native disclosure menu for ±1 minute and favorite creation. Escape restores focus to its summary.
- The main time display is a button. It opens a target-bound adjustment dialog with presets, signed free input and a live remaining-time preview. Closing without applying does not mutate a timer.
- The preview checks the existing duration and delta constraints. Local timers use the same calculation; remote timers still use one signed-delta POST to the existing endpoint and are validated server-side.
- PWA cache revision v49. No new runtime dependency or persistence format.

Regression: build the standalone edition using `python3 scripts/build-static.py --version dev-v49`, then run `python3 scripts/test-r52-browser.py` with Chromium and Playwright installed. The targeted Go test checks server adjustment and regular expiration, and the Node local timer test checks the shared signed adjustment helpers.
