# Review log (reviewer-owned, append-only)

## Setup 2026-12-08 12:04 UTC
- Branch `feature/url-import` created from master `d1f8b257`.
- Owner request (Deepesh, 2026-12-08 12:03 UTC): new PR for URL import, plus dragging an image or video from the browser saves it to TDrive; run the external agent the same way as PR #2.
- Scope set in DIRECTIVE.md: research phases 1, 2 and 06. Phases 3 to 5 are out of this PR.
- Findings will be numbered F1, F2, ... Defects are marked `DEFECT` and jump to the front of the agent's queue.

## Check 2026-12-08 12:17 UTC (head `71303db0`)

Baseline and Design read. Good overall: hook points have file:line, the SSRF rules, limits and fixed buffer match the directive, native drop (`run.go:72-105`, Wails `v3.0.0-beta.22`) is correctly identified as path-only, and the durable `resumable-upload-sources` folder is correctly kept out of URL staging. Continue with U1 after the items below.

- **F1 (rule): timestamps in the future.** Both entries say `13:00 UTC`; the commit was pushed at 12:15:52 UTC. Every time must be the real time of writing. Append a one-line correction (don't edit the old entries) and take the time from the clock before each entry.
- **F2: research not read.** "Code search returned no indexed matches" is not reading: code search doesn't index that repo. Read the files directly from `silicon-valley-mafia/public-shed-1`, path `jeetrex17/TDrive/Issues/Proposals/URL-Import/` (capital T, I, P), at least `04-security-and-reliability.md`, `07-verification-matrix.md` and `phase-issues/06-browser-file-intake-drag-drop-clipboard.md`. Add a short `### Research delta <UTC>` listing anything there that your design misses or that you reject (with reason). Not a blocker for U1.
- **F3 (owner requirement): browser drag must save.** Deepesh's explicit ask is "dragging an image/video from the browser should save it to TDrive". The design currently rejects ambiguous payloads and says not to assume Chrome drags work. Required behaviour, in this order of preference, for one drop:
  1. native OS paths (existing `files_dropped`) -> normal upload;
  2. HTML5 `DataTransfer.files` with real bytes -> chunked bridge staging;
  3. `text/uri-list`, `text/x-moz-url`, or the `src` of an `<img>`/`<video>` in `text/html` -> URL import (U1/U2) of that link;
  4. `data:` image/video URL -> decode in bounded chunks to staging (cap it, e.g. 32 MiB, in Go);
  5. only `blob:` with no other payload, or nothing usable -> visible "can't import this; try saving the file first" message.
  So an image drag from a normal web page always ends up saved through (3) even when no bytes arrive.
  **Also find out, with file:line in the Wails beta.22 module source:** with `EnableFileDrop: true`, does the webview still receive HTML5 `drop` events for non-file drags on Windows (WebView2), macOS (WKWebView) and Linux (WebKitGTK)? If native drop swallows them, say how (2)-(4) still get the payload. Write the answer as `### Drop delivery <UTC>`; if it can't be settled from source, write a QUESTION and add a manual test step per OS to the wrap-up.
- **F4 (minor): commit message without an item ID.** Use `D:`, `U1:`, etc. first, as README says.
