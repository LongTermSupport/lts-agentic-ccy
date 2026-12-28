# Fact check: task 2.8, the changed statements

Scope: the lines of `PLAN.md` that this change adds or rewrites under task 2.8. Judged against the
current tree and local refs. CI results and go-qa-ci's behaviour are not checked here.

## Refuted claims

None.

## All claims

| #   | Claim                                                                                              | Verdict           | Evidence                                                                                                                                                                                                          |
| --- | -------------------------------------------------------------------------------------------------- | ----------------- | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| 1   | "At go-qa-ci v0.14.0 they did not"                                                                 | UNVERIFIABLE-HERE | The pin was v0.14.0 (`git grep go-qa-ci e510a9eeb -- qa/go.mod`) and the stage comment there says CI's docs-only run does not run it. A docs-only run at that pin would settle it.                                |
| 2   | "the reusable workflow's docs-only mode named its tools with `-t` (`record`, ..., `ci`)"           | UNVERIFIABLE-HERE | go-qa-ci's `reusable-go-qa.yml` at `4292a7c03e43` settles it.                                                                                                                                                     |
| 3   | "a named selection takes no other project stage"                                                   | UNVERIFIABLE-HERE | go-qa's selection code at v0.14.0 settles it.                                                                                                                                                                     |
| 4   | "a link that died by a docs-only change passed there, and failed the next run that had code in it" | UNVERIFIABLE-HERE | Follows from claims 1 to 3. The log of such a pair of CI runs would settle it.                                                                                                                                    |
| 5   | "Before: `e510a9eeb`" (a docs-only change before the bump)                                         | VERIFIED          | `git diff --name-only 758c32f23 e510a9eeb` lists three `.md` files; its pin is v0.14.0; `git merge-base --is-ancestor e510a9eeb 94598199a` succeeds. What the push carried is not recorded in the tree.           |
| 6   | "CI 52314080818, no `doc-links`"                                                                   | UNVERIFIABLE-HERE | The run's head commit and job log settle it.                                                                                                                                                                      |
| 7   | "The bump is on `main` at `94598199a`"                                                             | VERIFIED          | `git branch -r --contains 94598199a` lists `origin/main`; `git diff 758c32f23 94598199a` moves `qa/go.mod` to v0.16.0 and the go-qa-ci workflow refs to `041b984ac045`, and adds `docs_only = true` to the stage. |
