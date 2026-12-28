# Fact check: the judged-once sentence about the plan skip in `PLAN.md`

Scope: only the claims added by the diff to the "What an unchecked plan link costs" bullet.
No Go command was run.

## Refuted

None.

## Claims

| #   | Claim                                  | Verdict           | Evidence                                                                                                   |
| --- | -------------------------------------- | ----------------- | ---------------------------------------------------------------------------------------------------------- |
| 1   | "Judged once with that skip taken out" | VERIFIED          | `798f5c17d` removes only the `CLAUDE/Plan/=...` `-skip` line from the `doc-links` stage in `qa/go-qa.toml` |
| 2   | "(CI 52273379049, ..."                 | UNVERIFIABLE-HERE | The CI run record would settle it; the plan's journal entry `102826Z-finding-bd9745.md` states the same id |
| 3   | "... then reverted)"                   | VERIFIED          | `a00e5ad6f` restores that line; it is present in `qa/go-qa.toml` now                                       |
| 4   | "in 279 files"                         | VERIFIED          | `git grep -c -e '' 798f5c17d -- '*.md'`, less `.claude/` and `CLAUDE/core/`, lists 279 files               |
| 5   | "134 relative links"                   | UNVERIFIABLE-HERE | The `doc-links` output of that CI run would settle it                                                      |
| 6   | "no finding"                           | UNVERIFIABLE-HERE | The same CI run output                                                                                     |

## Note on reading the figures

The 279 files and 134 links are everything the stage judged in that run, not the files and links
under `CLAUDE/Plan/` alone (`qa/doclinks/doclinks.go:79-91`).
