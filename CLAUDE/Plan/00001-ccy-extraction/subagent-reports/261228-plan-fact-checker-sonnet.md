# Fact check: PLAN.md claims added or changed by the supplied diff

Scope: the diff's `PLAN.md` hunks (Tasks 2.3, 2.5, 2.6 and 3.2). Commit `d7856ba40` changes only
Task 2.6; the diff holds the other three as well. The diff also adds the whole of `HANDOVER.md`,
whose table rows were not checked. Nothing was built or run.

15 claims: 11 verified, 2 refuted, 2 unverifiable.

## Refuted

### 5. Task 2.5: a launch with no supervisor starts claude anyway

No longer true for every launch. `internal/ccystart/ccystart.go:332-336` refuses a launch with
`--teams` when there is no supervisor, and `ccystart.go:337-338` prints the "UNGUARDED" notice only
for the other launches. `internal/ccystart/unsupervised_test.go` covers both, and
`docs/ccy.md:2787-2792` describes it.

What it changes: step (1) of Task 2.5 reads as outstanding but is in the tree. The task text should
say step (1) is done, leaving step (2) (a default supervisor in the image), and the sentence about
current behaviour should be limited to launches without `--teams`.

### 13. Task 3.2: `CCY_VERSION` is the release number (v0.1.1)

`files/var/local/claude-yolo/claude-yolo:16` reads `CCY_VERSION="0.1.116"`, and the newest release
tag is `v0.1.116`.

What it changes: only the parenthetical. Drop the number, or word it as the number at the time the
task was done. The rest of the sentence holds.

## All claims

| #   | Claim                                                                                                            | Verdict           | Evidence                                                                                                                   |
| --- | ---------------------------------------------------------------------------------------------------------------- | ----------------- | -------------------------------------------------------------------------------------------------------------------------- |
| 1   | 2.3: "`HANDOVER.md` in this plan's folder: the fedora-desktop commit sha"                                        | VERIFIED          | `HANDOVER.md:7`                                                                                                            |
| 2   | 2.3: "each source path and where it landed"                                                                      | UNVERIFIABLE-HERE | The table is there; completeness needs the fedora-desktop tree at that commit                                              |
| 3   | 2.3: "the commands that read a file's earlier history"                                                           | VERIFIED          | `HANDOVER.md:54-55`                                                                                                        |
| 4   | 2.5: "The supervisor decision is `internal/ccystart` (`ccystart.go`, the "Supervisor:" block)"                   | VERIFIED          | `internal/ccystart/ccystart.go:303-339`                                                                                    |
| 5   | 2.5: with no supervisor file "it prints "not present … UNGUARDED" and starts claude anyway"                      | REFUTED           | `ccystart.go:332-338`                                                                                                      |
| 6   | 2.5: "the existing supervisor cases" in `start_test.go`                                                          | VERIFIED          | `internal/ccystart/start_test.go:54`, `:66`                                                                                |
| 7   | 2.5: `ccy.deploy_supervisor: true` is the setting that deploys the supervisor                                    | VERIFIED          | `docs/ccy.md:2099`, `:2123`; `ccystart.go:334`                                                                             |
| 8   | 2.5: issue 124 is this defect                                                                                    | VERIFIED          | `internal/ccystart/unsupervised_test.go:11` cites it for this defect; the issue itself was not opened                      |
| 9   | 2.6: "`docs/ccy.md` links to files this repository does not hold point at fedora-desktop"                        | VERIFIED          | All links in `docs/ccy.md` listed; the relative file targets left are tracked; `git ls-files` finds none of the moved ones |
| 10  | 2.6: "at a fixed commit"                                                                                         | VERIFIED          | Each fedora-desktop URL in `docs/ccy.md` carries `3f12d5fcaba87fad263cfee190f589a6ac50fe34`                                |
| 11  | 2.6: the sweep had "20 findings"                                                                                 | VERIFIED          | 20 distinct targets were rewritten; `pointer_resolves.py:239` counts each once per document                                |
| 12  | 2.6: the sweep went "to none"                                                                                    | UNVERIFIABLE-HERE | No relative file target in `docs/ccy.md` is missing; the whole corpus needs `docs-qa --sweep`                              |
| 13  | 3.2: "`CCY_VERSION` is the release number (v0.1.1)"                                                              | REFUTED           | `claude-yolo:16` is `0.1.116`                                                                                              |
| 14  | 3.2: "`qa/imagebump` and the `image-version-bump` stage fail an image-source change under the last tag's number" | VERIFIED          | `qa/imagebump/imagebump.go:65-104`, `:145-148`; `qa/go-qa.toml:153`                                                        |
| 15  | 3.2: "proved on a real git repository"                                                                           | VERIFIED          | `qa/imagebump/realgit_test.go:46-66` (read, not run)                                                                       |

## Seen beside the claims

`docs/ccy.md:1642` links to `../CLAUDE/QA.md#ccy-container-default-pids-limit`. The file is here,
but it has no such heading. This does not contradict Task 2.6, and `pointer-resolves` does not
check anchors (`pointer_resolves.py:4-7`).
