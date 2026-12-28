# Fact check: the Task 1.6 tick and its journal entry

Scope: the claims added or changed by the tick of Task 1.6 in `PLAN.md`, and the journal entry
`JOURNAL/2026-12-28/195419Z-action-6bbe37.md`.

## Claims

| #   | Claim                                                                                                | Verdict           | Evidence                                                                                                                                                                                                                                          |
| --- | ---------------------------------------------------------------------------------------------------- | ----------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| 1   | "`CLAUDE/QA.md` ... say[s] of the daemon-owned files ... which of the three an upgrade commit names" | VERIFIED          | `CLAUDE/QA.md:97-101`: `mkplan.bash` and `provision.sh` are named, `init.sh` is not. `git log HEAD --grep=UPGRADE_METADATA` agrees: `7a44a78b0` names `mkplan.bash`, `6b3dc43f1` names `provision.sh`, no `modified_files=` line names `init.sh`. |
| 2   | "the stage's comment in `qa/go-qa.toml` say[s] of the daemon-owned files what Task 1.4's row says"   | VERIFIED          | `qa/go-qa.toml:133-136` and `PLAN.md:104-105` both say no upgrade commit names `.claude/init.sh`. The comment does not mention `mkplan.bash` or `provision.sh`; neither does Task 1.4's row.                                                      |
| 3   | Both say "why the stage is still not on `main`"                                                      | VERIFIED          | `CLAUDE/QA.md:100-101` and `qa/go-qa.toml:133-136`: the bash files over the limits and `init.sh`; both point to Task 1.4. The `[[stage]]` is commented out (`qa/go-qa.toml:138-143`).                                                             |
| 4   | "Landed in `012b93fbe`."                                                                             | VERIFIED          | `012b93fbe` is a merge of `d2c8b0cc6` and `b215373a8`, contained in `origin/main`; against its first parent it changes `CLAUDE/QA.md` and `qa/go-qa.toml`.                                                                                        |
| 5   | Journal: "Task 1.6 done: landed in `012b93fbe`."                                                     | VERIFIED          | As for claim 4.                                                                                                                                                                                                                                   |
| 6   | Journal: `ci/land-qa-md-daemon-owned` and `ci/qa-md-daemon-owned` were "both merged into `main`"     | UNVERIFIABLE-HERE | `git branch -a --list '*qa-md-daemon-owned'` prints nothing, so no tip is left to test for either name. A record of each removed tip would settle it.                                                                                             |
| 7   | Journal: the two branches were "removed through the daemon"                                          | UNVERIFIABLE-HERE | Both are absent from local and remote-tracking refs (command above). `.claude/branch-removals.jsonl`, the one file of that name found, holds no line with either name. The daemon's removal record for them would settle it.                      |

## Refuted claims

None.
