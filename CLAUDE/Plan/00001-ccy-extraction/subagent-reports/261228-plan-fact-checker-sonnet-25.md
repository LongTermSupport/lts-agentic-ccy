# Plan 00001 fact check: Task 1.4, the `bash-limits` stage

Scope: only the claims the change to the Task 1.4 "Open" bullet of `PLAN.md` adds or changes,
judged against the tree at `72e2a9527`. No Go command was run.

5 claims: 4 verified, 1 refuted, 0 unverifiable.

## Refuted

**Claim 1: the `bash-limits` stage is "written and commented in `qa/go-qa.toml`".**

The stage is live: `qa/go-qa.toml:132-137` declares it, uncommented, with no `when`, so it is in
every run. Commit `72e2a9527` uncommented it, and `CLAUDE/QA.md:11` says the stage runs it. The
test of the wiring exists too (`qa/cmd/qa-bash-limits/stage_test.go`, added by `8d5bbb1d8`).

What it changes in the plan: the "Open" bullet asks for work that is done. What is left open is
what the stage reports. By claim 5 that includes `.claude/init.sh`, so the running stage would
fail on it until that is fixed. The bullet should say the stage is wired and name that finding.

## All claims

| #   | Claim (quoted)                                                                                                 | Verdict  | Evidence                                                                                                                                                                  |
| --- | -------------------------------------------------------------------------------------------------------------- | -------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| 1   | "the `bash-limits` stage, written and commented in `qa/go-qa.toml`"                                            | REFUTED  | `qa/go-qa.toml:132-137` is uncommented; `git show 72e2a9527` removes the comment marks.                                                                                   |
| 2   | "The gate exempts a daemon-owned file only while a hooks-daemon upgrade commit names it in `UPGRADE_METADATA`" | VERIFIED | `qa/bashlimits/daemonowned.go:75-84` and `gitrun.go:106` (commits reachable from HEAD). An unproven file is reported as a finding; it stays unmeasured (`scan.go:63-70`). |
| 3   | "`7a44a78b0` names `CLAUDE/Plan/mkplan.bash`"                                                                  | VERIFIED | The `modified_files=` line in that commit's `UPGRADE_METADATA` block holds it.                                                                                            |
| 4   | "but none names `.claude/init.sh`"                                                                             | VERIFIED | `git log --grep=UPGRADE_METADATA HEAD` gives `6f3c89ac1`, `24a593cda`, `6b3dc43f1`, `7a44a78b0`; no `modified_files=` line among them holds it.                           |
| 5   | "so by the gate's code the stage would report it"                                                              | VERIFIED | It is tracked and listed in `DaemonOwnedFiles` (`daemonowned.go:20`), so `daemonowned.go:77-82` adds an unshipped finding for it. Read from the code, not run.            |
