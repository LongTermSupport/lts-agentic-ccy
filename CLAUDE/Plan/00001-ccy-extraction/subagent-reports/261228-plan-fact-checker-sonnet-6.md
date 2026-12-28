# Fact check: Plan 00001, task 2.7 doc-links scope

Scope: the claims added or changed in `PLAN.md` about what `doc-links` judges. No Go command was
run.

10 claims: 6 verified, 0 refuted, 4 unverifiable.

## Refuted

None.

## Claims

| #   | Claim                                                                | Verdict           | Evidence                                                                                                                                                              |
| --- | -------------------------------------------------------------------- | ----------------- | --------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| 1   | "Not judged: links written in a plan's `JOURNAL/`"                   | VERIFIED          | `qa/go-qa.toml:195` skips `CLAUDE/Plan/**/JOURNAL/`; `covers` (`qa/doclinks/doclinks.go:44-51`) matches a `JOURNAL/` directory at any depth under `CLAUDE/Plan/`      |
| 2   | "under `.claude/` and under `CLAUDE/core/`"                          | VERIFIED          | `qa/go-qa.toml:196-197`; prefix match at `qa/doclinks/doclinks.go:47`                                                                                                 |
| 3   | "(each a named `-skip` in `qa/go-qa.toml`)"                          | VERIFIED          | `qa/go-qa.toml:195-197`: three `-skip` arguments, each with a reason                                                                                                  |
| 4   | "a dead link written in a plan's `JOURNAL/` is reported by no stage" | UNVERIFIABLE-HERE | `doc-links` skips it (claim 1). The stages built into go-qa-ci v0.14.0 are not on disk here; their source, or a run with a dead journal link planted, would settle it |
| 5   | "Plan files and indexes are judged"                                  | VERIFIED          | The only skip under `CLAUDE/Plan/` is the journal one (`qa/go-qa.toml:195`); every other tracked `.md` is judged (`qa/doclinks/doclinks.go:93-104`)                   |
| 6   | "Judged once with the whole of `CLAUDE/Plan/` in"                    | VERIFIED          | Commit `798f5c17d` removes the `CLAUDE/Plan/` skip from `qa/go-qa.toml`; `a00e5ad6f` puts it back. The run's result is claims 7, 8 and 10                             |
| 7   | "(CI 52273379049)"                                                   | UNVERIFIABLE-HERE | The CI run record would settle it                                                                                                                                     |
| 8   | "134 relative links"                                                 | UNVERIFIABLE-HERE | The `doc-links` output of that run would settle it                                                                                                                    |
| 9   | "in 279 files"                                                       | VERIFIED          | `git ls-tree -r --name-only 798f5c17d`, `.md` files outside `.claude/` and `CLAUDE/core/`: 279                                                                        |
| 10  | "no finding"                                                         | UNVERIFIABLE-HERE | The result of that CI run would settle it                                                                                                                             |

## Note

The figures in claims 8 and 9 are totals for everything the stage judged in that run, not for
`CLAUDE/Plan/` alone. Of the 279 files, 257 are under `CLAUDE/Plan/`, and 151 of those are in a
`JOURNAL/` directory.
