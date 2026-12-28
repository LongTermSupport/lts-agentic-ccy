# Fact check: Plan 00001, Tasks 1.4 (open item) and 1.5

Scope: the lines the diff adds or changes. The wiring was read on `origin/ci/bash-limits-stage`
(head `566dd232d`). CI results cannot be read from this tree. No Go command was run.

13 claims: 10 verified, 0 refuted, 3 unverifiable.

## Refuted

None.

## Notes on verified claims

- Claim 11: "listed" is not open to the change that lands the stage. The stage compares the
  allowlist with `origin/main`, where it exists and is empty, so an added entry fails as `added`
  (`qa/bashlimits/allowlist.go:353-368`). A list would have to reach `main` before the stage does.
  The removed text warned of this for an older base; the new text could say the order.
- Claim 12: the built-in tool covers the gate. The package `qa/bashlimits` also serves other code:
  `qa/imagebump`, `qa/cmd/qa-image-version-bump`, `qa/dockersteps`, `qa/shellglobs` and
  `qa/deadfunctions` use its `Git`, `OSGit` or `IsCandidate`. The go-qa-ci package
  `bashlimits/bashlimits.go` declares no `IsCandidate`. "Delete the copy" therefore also means
  moving those callers, which Task 1.5 does not say.

## Claims

| #   | Claim                                                                                 | Verdict           | Evidence                                                                                                                            |
| --- | ------------------------------------------------------------------------------------- | ----------------- | ----------------------------------------------------------------------------------------------------------------------------------- |
| 1   | "the stage is wired on `ci/bash-limits-stage` as `project-bash-limits`"               | VERIFIED          | Branch `qa/go-qa.toml` holds `name = "project-bash-limits"`, running `./cmd/qa-bash-limits --base origin/main`                      |
| 2   | "go-qa v0.16.0 has a built-in `bash-limits` tool"                                     | VERIFIED          | `qa/go.mod` pins v0.16.0; that module's `README.md:40` and `docs/bash-limits.md` describe the tool                                  |
| 3   | "off here"                                                                            | VERIFIED          | Off by default (`docs/bash-limits.md`); branch `qa/go-qa.toml` `[tools]` sets no `bash_limits`                                      |
| 4   | "its wiring held by a test"                                                           | VERIFIED          | Branch `qa/cmd/qa-bash-limits/stage_test.go`, `TestTheBashLimitsStageRunsInEveryRun`                                                |
| 5   | "red first, CI 52344811650"                                                           | UNVERIFIABLE-HERE | The CI run record would settle it. The test commit `8d5bbb1d8` does precede the wiring commit `72e2a9527`                           |
| 6   | "It is not on `main`"                                                                 | VERIFIED          | `git merge-base --is-ancestor 72e2a9527 origin/main` fails                                                                          |
| 7   | "its run, CI 52346847878, reports 18 findings"                                        | UNVERIFIABLE-HERE | The CI log would settle it. The branch journal entry `172911Z-finding-1ba396.md` records the same                                   |
| 8   | "17 bash files over the limits" (and `.claude/init.sh`)                               | UNVERIFIABLE-HERE | The CI log or a gate run would settle it. The journal entry names 17 files; with `init.sh` that makes 18                            |
| 9   | "`.claude/init.sh`, which no hooks-daemon upgrade commit names in `UPGRADE_METADATA`" | VERIFIED          | `git log --grep=UPGRADE_METADATA` on the branch: no `modified_files=` line names it; `mkplan.bash` and `provision.sh` are named     |
| 10  | "The allowlist gains no entry"                                                        | VERIFIED          | `qa/bash-limits.allowlist` holds comments only; the branch diff under `qa/` does not touch it                                       |
| 11  | "Landing it needs the files ported or listed and `init.sh` proven or exempted"        | VERIFIED          | Breach and `unshipped` findings fail the gate (`qa/bashlimits/daemonowned.go`, `VerifyDaemonOwned`). See the note above on "listed" |
| 12  | "go-qa's built-in `bash-limits` tool does the job of the copy"                        | VERIFIED          | `docs/bash-limits.md`: same limits, ratchet, daemon-owned proof and `masked` rule; both measurer version 2. See the note above      |
| 13  | "the copy in `qa/bashlimits`"                                                         | VERIFIED          | `git ls-files qa/bashlimits`; imported by `qa/cmd/qa-bash-limits/main.go`                                                           |
