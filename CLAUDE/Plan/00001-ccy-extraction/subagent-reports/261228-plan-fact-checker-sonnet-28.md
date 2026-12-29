# Fact check: Plan 00001 task 1.6, its journal entry and the QA.md sentences

Scope: the claims added or changed by the branch diff against `origin/main` (`PLAN.md` task 1.6,
`JOURNAL/2026-12-28/191745Z-finding-4b094c.md`, two sentences in `CLAUDE/QA.md`). Nothing was run
apart from read-only git and file searches.

13 claims: 10 verified, 0 refuted, 3 unverifiable here.

## Refuted claims

None.

## Claims

| #   | Quoted claim                                                                                                                                                                       | Verdict           | Evidence                                                                                                                                                                        |
| --- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ----------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| 1   | Task 1.6: `CLAUDE/QA.md` says "what Task 1.4's row says: which of the three an upgrade commit names, and why the stage is still not on `main`" (an intention; its premise checked) | VERIFIED          | `PLAN.md:101-106` names `init.sh` as unnamed and gives the reason; that the other two are named follows from claims 4 and 5, not from the row's words                           |
| 2   | "Task 1.6 opened"                                                                                                                                                                  | VERIFIED          | `PLAN.md:110`                                                                                                                                                                   |
| 3   | "`CLAUDE/QA.md` says no upgrade commit names a daemon-owned file"                                                                                                                  | VERIFIED          | The `origin/main` text ("No such commit exists yet"); this branch's `QA.md:99-101` replaces it                                                                                  |
| 4   | "`7a44a78b0` naming `CLAUDE/Plan/mkplan.bash`"                                                                                                                                     | VERIFIED          | Its `modified_files=` list in `git log origin/main`                                                                                                                             |
| 5   | "`6b3dc43f1` naming `.claude/provision.sh`"                                                                                                                                        | VERIFIED          | Its `modified_files=` list                                                                                                                                                      |
| 6   | "no `modified_files=` list seen names `.claude/init.sh`"                                                                                                                           | VERIFIED          | `git log origin/main --grep=UPGRADE_METADATA`: four commits (`6f3c89ac1`, `24a593cda`, `6b3dc43f1`, `7a44a78b0`); `6f3c89ac1` has no list, and none of the other three names it |
| 7   | "`ci/land-plan-00036-close` and `ci/plan-00036-close`, both merged into `main` at `d2c8b0cc6`"                                                                                     | UNVERIFIABLE-HERE | `d2c8b0cc6` is a merge of `bcc1b03d3`, which fits, but neither ref remains to compare; the removal record's tips would settle it                                                |
| 8   | "removed through the daemon"                                                                                                                                                       | UNVERIFIABLE-HERE | No local or remote-tracking ref of either name remains; `.claude/branch-removals.jsonl` has no line containing `plan-00036`; the daemon's removal record would settle how       |
| 9   | "Upgrade commits name `mkplan.bash` and `provision.sh`"                                                                                                                            | VERIFIED          | Claims 4 and 5                                                                                                                                                                  |
| 10  | "none names `init.sh`"                                                                                                                                                             | VERIFIED          | Claim 6                                                                                                                                                                         |
| 11  | "The stage is not on `main`"                                                                                                                                                       | VERIFIED          | `origin/main:qa/go-qa.toml:133-139`: "NOT WIRED YET", stage commented out; it is wired on `origin/ci/bash-limits-stage` as `project-bash-limits`                                |
| 12  | "it reports `init.sh`"                                                                                                                                                             | VERIFIED          | By the code, not a run: `daemonowned.go:75-82` reports a listed file that no list names; `gitrun.go:105-110` reads the lists from commits reachable from `HEAD`                 |
| 13  | "and the bash files over the limits"                                                                                                                                               | UNVERIFIABLE-HERE | Matches `PLAN.md:104` (17 files, CI 52346847878); the run's log or a fresh run would settle it                                                                                  |

## How `qa/bashlimits` reads the lists

`upgradeShippedFiles` (`qa/bashlimits/gitrun.go:105`) takes the message body of every commit
reachable from `HEAD` that contains `<<<UPGRADE_METADATA`. `ParseUpgradeMetadata`
(`qa/bashlimits/daemonowned.go:49`) collects the comma-separated paths of each `modified_files=`
line inside a block, so one naming commit is enough. On this history `mkplan.bash` and
`provision.sh` count and `init.sh` does not.

## Outside the diff, but the same fact

`qa/go-qa.toml:133-137` (the same on `origin/main`) is stale. It says the gate reports
`CLAUDE/Plan/mkplan.bash` because no upgrade commit names it, and to wire the stage once such a
commit exists. Commit `7a44a78b0` names it, and the reason recorded in task 1.4 is now `init.sh` and
the files over the limits. Task 1.6 names only `CLAUDE/QA.md`, so this comment is not covered by it.
