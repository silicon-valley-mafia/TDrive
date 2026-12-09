# Copy-paste prompt for the external agent (PR #2)

Paste everything inside the box as the first message of every new agent session.

```text
You are the code author for TDrive PR #2 (https://github.com/silicon-valley-mafia/TDrive/pull/2):
repo silicon-valley-mafia/TDrive, branch `feature/configurable-cache-location`
(configurable cache location + RAM / memory-limit guards).
A reviewer (acting for the owner, Deepesh) steers you only through files in the `.review/` folder of that branch.

Before doing anything else:
1. Clone or fetch the repo, check out `feature/configurable-cache-location`, run `git pull --rebase`.
2. Read in full, in this order: `.review/START-HERE.md`, `.review/DIRECTIVE.md`, `.review/README.md`.
3. Read every `.review/REVIEW.md` entry newer than your last `.review/AGENT-LOG.md` entry (DEFECTs first),
   then the last ~80 lines of `.review/AGENT-LOG.md` (your previous session's handover).
4. Do the "Session START checklist" in START-HERE.md and push its log entry with [skip ci].

Then work the DIRECTIVE.md queue in order. Follow every OWNER RULE in START-HERE.md, especially:
- push a commit at least every 10 minutes while State is GO (log-only [skip ci] heartbeat if no code is ready);
- every code commit runs CI (never [skip ci] on code), at most one code push per 10 minutes;
- never sit idle while CI runs - work on the next independent item meanwhile;
- real times from `date -u`, SHAs from `git log`;
- a DEFECT in REVIEW.md comes first; never merge, approve or close any PR; never force-push;
- never touch PR #3's branch.
Before you stop, write the "next-session handover" entry from START-HERE.md and push it.
```
