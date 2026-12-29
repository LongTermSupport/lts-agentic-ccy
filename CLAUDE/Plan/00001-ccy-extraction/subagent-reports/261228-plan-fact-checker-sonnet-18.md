# Fact check: task 2.8, marked done

Scope: the lines of `PLAN.md` that this change adds or rewrites under tasks 2.7, 2.8 and 2.17.
Judged against the current tree and local refs. CI results are not checked here.

## Claims

| #   | Claim                                                           | Verdict           | Evidence                                                                                                                                                                                       |
| --- | --------------------------------------------------------------- | ----------------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| 1   | "The docs-only push is task 2.8" (with its link)                | VERIFIED          | Task 2.8 is in `PLAN.md`; the heading of the link is at `DELIVERED.md:50`, and `DELIVERED.md:59` says the same.                                                                                |
| 2   | Task 2.8 done: "Docs-only runs carry the `doc-links` stage"     | VERIFIED          | `qa/go-qa.toml:187-190` marks the stage `docs_only = true`; `qa/go.mod:11` is v0.16.0; `.github/workflows/ci.yml:25-26` says such stages run on a docs-only change. The run itself is claim 5. |
| 3   | "After: `7b903f774`" (a documentation-only push after the bump) | VERIFIED          | `git diff --name-only origin/main 7b903f774` lists three `.md` files, with `origin/main` at `94598199a`, its parent; `origin/ci/doc-links-docs-run` contains the commit.                       |
| 4   | "CI 52327862034" (the run of that commit)                       | UNVERIFIABLE-HERE | The run's head commit settles it.                                                                                                                                                              |
| 5   | "`doc-links` passed in both `go-qa` jobs"                       | UNVERIFIABLE-HERE | The two job logs settle it. That there are two `go-qa` jobs, one per architecture, agrees with `ci.yml:11`.                                                                                    |
| 6   | The job ids 161839062588 and 161839062614                       | UNVERIFIABLE-HERE | The run's job list settles it.                                                                                                                                                                 |
| 7   | "What a docs-only run does rests on go-qa-ci and was task 2.8"  | VERIFIED          | `ci.yml:50` calls go-qa-ci's reusable workflow; task 2.8 is checked.                                                                                                                           |

## Refuted claims

None.
