# Fact check: PLAN.md, the Task 1.4 open item

Scope: only the claims the diff adds or changes. Checked by reading the current tree and the
commit log. No Go command was run, so what the stage would report is read from its code.

## Refuted

### 4. "the one file the stage was held for"

`CLAUDE/Plan/mkplan.bash` is not the only file that holds the stage. `.claude/init.sh` does too.

- It is tracked, it is a bash file by its extension, and it is on `DaemonOwnedFiles`
  (`qa/bashlimits/daemonowned.go:20`).
- The gate drops the exempt standing of a listed file that no upgrade commit names, and reports
  it (`daemonowned.go:75-83`, called from `qa/bashlimits/app.go:213-217`).
- Four commits reachable from `HEAD` carry an `UPGRADE_METADATA` block: `6f3c89ac1`,
  `24a593cda`, `6b3dc43f1` and `7a44a78b0`. None names `.claude/init.sh`. `7a44a78b0` names
  `mkplan.bash` and `6b3dc43f1` names `.claude/provision.sh`. The clone is not shallow.
- Later commits that change `.claude/init.sh`, such as `bf409d906`, carry no block.

What it changes in the plan: wiring the stage now would fail on `.claude/init.sh`. The task needs
a way to clear it, such as an upgrade commit that names the file. The plan also says the
allowlist gains no entry.

## Claims

| #   | Claim                                                                                                          | Verdict  | Evidence                                                                                   |
| --- | -------------------------------------------------------------------------------------------------------------- | -------- | ------------------------------------------------------------------------------------------ |
| 1   | "the `bash-limits` stage, written and commented in `qa/go-qa.toml`"                                            | VERIFIED | `qa/go-qa.toml:139-144`                                                                    |
| 2   | "The gate exempts a daemon-owned file only while a hooks-daemon upgrade commit names it in `UPGRADE_METADATA`" | VERIFIED | `daemonowned.go:75-83`; `gitrun.go`, `upgradeShippedFiles` (commits reachable from `HEAD`) |
| 3   | "`7a44a78b0` names `CLAUDE/Plan/mkplan.bash`"                                                                  | VERIFIED | its `modified_files=` line; it is an ancestor of `HEAD`                                    |
| 4   | "the one file the stage was held for"                                                                          | REFUTED  | see above                                                                                  |

## Outside the diff, stale for the same reason

- `CLAUDE/QA.md:99-100` says no upgrade commit names any of the three daemon-owned files. Two
  are now named.
- `qa/go-qa.toml:133-137` says this repository has no commit naming `mkplan.bash`.
