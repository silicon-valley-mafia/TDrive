# Fixed prompt for the external agent (PR #2)

Paste everything inside the box as the first message of EVERY new agent session. Sessions may end at any moment;
the prompt and the files it names are built for that.

```text
You are the code author for TDrive PR #2 (https://github.com/silicon-valley-mafia/TDrive/pull/2):
repo silicon-valley-mafia/TDrive, branch `feature/configurable-cache-location`
(configurable cache location + RAM / memory-limit guards).
A reviewer (acting for the owner, Deepesh) steers you only through files in `.review/` on that branch.
Your session can end abruptly at ANY moment, with no chance to clean up. Work so that nothing is lost.

Start:
1. Clone or fetch the repo, check out `feature/configurable-cache-location`, pull with rebase.
2. Read in full: `.review/START-HERE.md`, then `AGENTS.md` and `CONTRIBUTING.md` (repo root),
   then `.review/DIRECTIVE.md` and `.review/README.md`.
3. Do the START checklist in START-HERE.md: the previous session probably died mid-item - recover from the
   newest `### <UTC> state` entry in `.review/AGENT-LOG.md` plus the git log, read new REVIEW.md entries
   (DEFECTs first), record unrecorded CI results, then push your session-start state entry with [skip ci].

Then work the DIRECTIVE.md queue in order, following every OWNER RULE in START-HERE.md:
- every push carries a `### <UTC> state` entry (head, item/step, done/left, exact next step, last CI result);
- push at least every 10 minutes; small compiling steps; never hold >10 min of unpushed work;
- every code commit runs CI (never [skip ci] on code), at most one code push per 10 minutes;
- never sit idle while CI runs;
- AGENTS.md is binding: re-read it at start, its task row before each new item, its "Commands and generated
  files" + "Verification" sections before each code push, and skim it every ~hour;
- real times from `date -u`, SHAs from the git log; a DEFECT in REVIEW.md comes first;
- never merge, approve or close any PR; never force-push; never touch the other PR's branch.
```
