# Fact check: closed detail of tasks 1.3 and 2.7 moved to DELIVERED.md

Scope: the lines the diff adds or changes in `PLAN.md` and `DELIVERED.md`, judged against the
current tree.

## Refuted, most consequential first

The first three are text carried over unchanged from the removed lines: the move is faithful, but
the new file states it in the present tense and it no longer holds.

- R1 (claim 10): the required check list is not the eight names given. It now has eleven, with
  runner suffixes on the cross build and public-safety names. A reader would set branch protection
  wrongly. Date the sentence to `46de99f` or point at the file without listing names.
- R2 (claim 8): `ci.yml` no longer has the triggers described. It runs on every branch, on
  semver-shaped tags, on pull requests, manual runs and a weekly schedule.
- R3 (claim 9): there is no `changes` gate, and a docs-only change does not skip every other job.
  Each reusable workflow's Scope job decides, and go-qa still runs its repo-wide defences.
- R4 (claim 4): `DELIVERED.md` says it holds the detail for the closed tasks. It holds tasks 1.3
  and 2.7 only; 1.1, 1.2, 2.3, 2.6, 2.17 and 3.2 are closed and keep their detail in `PLAN.md`.
  Say "for the closed tasks moved here".

## Move fidelity and anchors

Nothing the removed lines said is missing. The only differences: `DELIVERED.md` drops ", open"
after "task 2.8" (`PLAN.md` keeps it); the "Judged once" sentence is now its own bullet; a
paragraph break precedes "They run under two". Both anchors match their headings under the slug
rule in `qa/doclinks/markdown.go:140`.

`DELIVERED.md` is not yet tracked, and the `doc-links` stage refuses a link to an untracked file.
It must be committed together with `PLAN.md`.

## Claims

| No. | Claim                                                                                              | Verdict           | Evidence                                                                                   |
| --- | -------------------------------------------------------------------------------------------------- | ----------------- | ------------------------------------------------------------------------------------------ |
| 1   | "CI and public safety call go-qa-ci's reusable workflows, pinned by sha"                           | VERIFIED          | `ci.yml:49,61`, `public-safety.yml:42`                                                     |
| 2   | `DELIVERED.md#task-13-go-qa-cis-reusable-workflows`                                                | VERIFIED          | heading at `DELIVERED.md:6`                                                                |
| 3   | `DELIVERED.md#task-27-the-first-runs-of-the-doc-links-stage`                                       | VERIFIED          | heading at `DELIVERED.md:46`                                                               |
| 4   | "This file holds what was decided, built and proved for the closed ones"                           | REFUTED           | only two `##` sections; other `[x]` tasks in `PLAN.md`                                     |
| 5   | "The docs-only push is task 2.8, open"                                                             | VERIFIED          | task 2.8 is unchecked in `PLAN.md`                                                         |
| 6   | `public-safety.yml` runs on every push of any branch or tag and every pull request, no path filter | VERIFIED          | `public-safety.yml:20-25`                                                                  |
| 7   | Each push has its own concurrency group; only one pull request's runs collapse                     | VERIFIED          | `ci.yml:43-45`, `public-safety.yml:36-38`                                                  |
| 8   | `ci.yml` runs on `main`, `ci/**`, `release/**`, `v*` tags, pull requests, manual runs              | REFUTED           | `ci.yml:29-36`                                                                             |
| 9   | "its `changes` gate picks how much runs: a docs-only change skips every other CI job"              | REFUTED           | `ci.yml:22-28,70,114`                                                                      |
| 10  | "exactly the eight check names `.github/actions-qa-ci.yml` lists"                                  | REFUTED           | `actions-qa-ci.yml:7-29` lists eleven                                                      |
| 11  | Detailed full-suite paths and the no-passed-commit conditions                                      | UNVERIFIABLE-HERE | read go-qa-ci's Scope job at the pinned sha; `ci.yml:27-28` also names the weekly schedule |
| 12  | Two `actionsqaci.docsOnlyPush` exceptions, decision in kit issue 2                                 | VERIFIED          | `actions-qa-ci.yml:34-43`                                                                  |
| 13  | Built on `ci/go-qa-ci-reusable` at `62e7338` everywhere, which also did Task 1.2                   | UNVERIFIABLE-HERE | history; the tree now pins `4292a7c` (`ci.yml:49`) and v0.14.0 (`qa/go.mod:11`)            |
| 14  | `main` (`46de99f`) held both workflows at `62e7338`; its runs passed                               | UNVERIFIABLE-HERE | the forge's run records                                                                    |
| 15  | `1820532` is an ancestor of `main`                                                                 | VERIFIED          | `git log --ancestry-path 1820532..HEAD` lists commits                                      |
| 16  | Branch protection state, read from the API                                                         | UNVERIFIABLE-HERE | the branch protection API                                                                  |
| 17  | CI 52273379049: 134 relative links in 279 files, no finding                                        | UNVERIFIABLE-HERE | that run's log                                                                             |
| 18  | First run red on two anchors, 74 links in 22 files; 72 judged after; fixture heading caught        | UNVERIFIABLE-HERE | the run logs of that time                                                                  |
| 19  | The two anchor links in `docs/ccy.md` and `docs/ccy-changelog.md` are URLs now                     | VERIFIED          | `docs/ccy.md:1642`, `docs/ccy-changelog.md:4818`                                           |
