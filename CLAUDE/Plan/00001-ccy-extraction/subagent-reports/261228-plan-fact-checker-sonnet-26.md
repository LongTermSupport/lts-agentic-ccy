# Fact check: Plan 00001, Task 1.4, the bash-limits stage

Scope: the claims added or changed by the Task 1.4 "Open" bullet of `PLAN.md`, judged against the
current tree and go-qa-ci v0.16.0 in the module cache. No test or go command was run.

10 claims: 8 verified, 1 refuted, 1 unverifiable.

## Refuted

### Claim 1: "the gate runs in every run as the `project-bash-limits` stage"

The stage has no `when`, so full and diff runs include it, but it has no `docs_only = true`
(`qa/go-qa.toml:132-138`). CI's run for a change to documentation alone uses `--docs-only`, which
selects only the built-in documentation defences and the stages marked `docs_only`
(go-qa-ci `internal/tools/tools.go:102-117`; `.github/workflows/ci.yml:25-26`). The stage is
skipped there. A run with a `-t` list runs it only if named (`qa/go-qa.toml:178-180` says so of
`doc-links`).

What it changes in the plan: say "in every full and diff run" (not CI's documentation-only run).
The wiring test asserts only an empty `when` (`qa/cmd/qa-bash-limits/stage_test.go:39-42`). The
practical effect is small, since a documentation-only change edits no bash file.

## All claims

| #   | Claim                                                                                                          | Verdict           | Evidence                                                                                                                                                                                                                  |
| --- | -------------------------------------------------------------------------------------------------------------- | ----------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| 1   | "the gate runs in every run as the `project-bash-limits` stage"                                                | REFUTED           | Stage name is right (`qa/go-qa.toml:134`); it is not `docs_only`, so `--docs-only` runs skip it (see above).                                                                                                              |
| 2   | "its wiring held by a test"                                                                                    | VERIFIED          | `qa/cmd/qa-bash-limits/stage_test.go:16-55` requires the stage, an empty `when`, `./cmd/qa-bash-limits` and `--base origin/main`.                                                                                         |
| 3   | "(red first, CI 52344811650)"                                                                                  | UNVERIFIABLE-HERE | The CI run's log would settle it. Commit order agrees: the test (`8d5bbb1d8`) precedes the wiring (`72e2a9527`).                                                                                                          |
| 4   | "go-qa v0.16.0 has a built-in `bash-limits` tool"                                                              | VERIFIED          | go-qa-ci `internal/tools/tools.go:42`; `CHANGELOG.md:310`. Pinned at v0.16.0 by `qa/go.mod:11`.                                                                                                                           |
| 5   | "off here"                                                                                                     | VERIFIED          | `[tools]` in `qa/go-qa.toml:16-21` does not set `bash_limits`; the default `Tools` omits `BashLimits` (go-qa-ci `internal/config/config.go:349-353`).                                                                     |
| 6   | "so that name is taken"                                                                                        | VERIFIED          | `CheckStages` rejects a stage named like a built-in tool, enabled or not (go-qa-ci `internal/tools/tools.go:154-166`).                                                                                                    |
| 7   | "The gate exempts a daemon-owned file only while a hooks-daemon upgrade commit names it in `UPGRADE_METADATA`" | VERIFIED          | For the single files of `DaemonOwnedFiles`: `qa/bashlimits/daemonowned.go:72-85`, `gitrun.go:103-111` (commits reachable from HEAD). The daemon-owned trees are exempted by path, with no such proof (`exempt.go:57-61`). |
| 8   | "none names `.claude/init.sh`"                                                                                 | VERIFIED          | `git log --grep=UPGRADE_METADATA` gives 4 commits (`6f3c89ac1`, `24a593cda`, `6b3dc43f1`, `7a44a78b0`); no `modified_files` line in them names it. The clone is not shallow.                                              |
| 9   | "Not decided: the built-in tool in place of ..." (that the choice exists)                                      | VERIFIED          | Both exist: the built-in (claim 4) and the in-tree stage command (`qa/go-qa.toml:138`).                                                                                                                                   |
| 10  | "the copy in `qa/bashlimits`"                                                                                  | VERIFIED          | `qa/bashlimits` is tracked here with its own exemption table (`exempt.go:53-62`), separate from the built-in. Its origin outside this repository was not checked.                                                         |

"What the stage reports is fixed or gets a row; the allowlist gains no entry" is an intention and
was not judged.
