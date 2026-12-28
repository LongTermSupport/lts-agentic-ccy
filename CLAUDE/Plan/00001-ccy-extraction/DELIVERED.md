# Plan 00001: the detail of closed tasks

[PLAN.md](PLAN.md) holds each task's state. This file holds what was decided, built and proved for
the closed tasks whose detail was moved here.

## Task 1.3: go-qa-ci's reusable workflows

This is the state as delivered at `46de99f`, not the state now: the workflows and the required
check names have changed since. For those, read `.github/workflows/` and
`.github/actions-qa-ci.yml`.

go-qa-ci's reusable workflows (go-qa-ci issue 23). When they land, the go-qa, cross-build,
gitleaks and public-safety jobs are replaced by calls to them, pinned by sha, and the required
check names in `.github/actions-qa-ci.yml` and the branch protection change in the same commit.
Both workflows run on documentation-only pushes too. `public-safety.yml` (gitleaks and the
denylist scan) runs in full on every push of any branch or tag and on every pull request, with no
path filter. In both workflows each push runs in a concurrency group of its own (only runs of one
pull request collapse), so a newer push never cancels or replaces a run and every commit `main`
holds keeps its verdicts. `ci.yml` runs on pushes to `main`, `ci/**` and `release/**`, `v*` tags,
pull requests and manual runs, and its `changes` gate picks how much runs: a docs-only change
skips every other CI job (counted as passed), a code change runs go-qa's diff mode (the changed
packages and their importers), and the full suite runs on a changed file under `.github/` or
`qa/`, a root `go.mod`, `go.sum`, `go.work` or `go.work.sum`, or a `.golangci.*` file at any
depth; on a tag push (`v*`); on a push to a `release/**` branch or a pull request from a
`release/*` branch; and whenever there is no passed commit to measure from (a manual run, a
`before` of all zeros, or a commit missing from the clone).

They run under two `actionsqaci.docsOnlyPush` exceptions (the owner's decision,
[lts-agentic-go-kit issue 2](https://github.com/LongTermSupport/lts-agentic-go-kit/issues/2));
if an actions-qa-ci release reads `docsOnly.exempt`, they become exempt entries in the same
change.

- Built on `ci/go-qa-ci-reusable`, pinned at go-qa-ci `62e7338` (its pull request 31) in every
  `uses:`, `go-qa-ci-ref` and `qa/go.mod`, which also does Task 1.2 (no seed step). A called job
  reports as `<caller job> / <inner job>`, so every required name but `actions-qa-ci` changes;
  `.github/actions-qa-ci.yml` lists the new ones. `main` moves once the owner has set the
  protection to them.
- Acceptance: a run on `ci/<topic>` is green, `actions-qa-ci` reports nothing, and the branch
  protection requires the new check names (compared with `actions-qa check --online`).
- Evidence: `main` (`46de99f`) holds `ci.yml` and `public-safety.yml` calling go-qa-ci's reusable
  workflows at `62e7338` (the `ci/go-qa-ci-reusable` tip `1820532` is an ancestor of `main`, and
  its CI and Public safety runs passed). Branch protection on `main` requires exactly the eight
  check names `.github/actions-qa-ci.yml` lists (`go-qa / Scope`, `go-qa / go-qa (ubuntu-24.04)`,
  `go-qa / go-qa (ubuntu-24.04-arm)`, `cross-build / Scope`, `cross-build / Cross build`,
  `actions-qa-ci`, `public-safety / Secret scan (gitleaks)`,
  `public-safety / Denylist scan (tree and history)`), with signed commits required and force
  pushes and deletions refused, read from the branch protection API; `actions-qa check --online`
  itself needs a token and was not run.

## Task 2.7: the first runs of the `doc-links` stage

- Judged once with the whole of `CLAUDE/Plan/` in (CI 52273379049): 134 relative links in 279
  files, no finding.
- First run, the stage alone: red on two anchors, 74 relative links in 22 files:
  `../CLAUDE/QA.md#ccy-container-default-pids-limit` in `docs/ccy.md` and
  `../CLAUDE/QA.md#ccy-image-sources` in `docs/ccy-changelog.md`. Both are URLs now, so the stage
  judges 72 relative links. A heading in the test's own fixture linked a file the fixture did not
  hold; the stage's rule, run by the tests, caught it.
- Proved on a branch that carries `qa/`; the docs-only push is task 2.8.
