# Plan 00001: ccy extraction

**Status**: In Progress (Task 1.1 done; the import waits on fedora-desktop Plan 00270 Phase 1 and on the kit and teamchat extractions)
**Created**: 2026-12-04
**Owner**: dev
**Priority**: Medium

## Overview

ccy grew up inside fedora-desktop, a Fedora workstation's Ansible repository. fedora-desktop
Plan 00270 ("go repo split") moves its Go code into standalone public repositories: the shared
leaves to `lts-agentic-go-kit` (kit), the v2 agent-team bus to `lts-agentic-teamchat`
(teamchat), and ccy here. This plan is that plan's Phase 4 (extract ccy) and Phase 5 (contained
mode, issue 441 of fedora-desktop), seen from this repository's side: what this repository must
hold, build, test and release before fedora-desktop can install ccy from it and delete its own
copy.

The repository already has its scaffolding: the Go module, go-qa-ci pinned and gating, the CI
jobs `main` is protected by, the hooks daemon in its strict configuration, and the plan
workflow. No ccy code is here yet. The code arrives as one clean import (no history, the owner's
decision Q2 in fedora-desktop Plan 00270), carries the v2 bus only (decision Q4), and is released
as signed binaries for amd64 and arm64 plus a payload tarball of the image sources, bash launcher
and plugins.

## Goals

- ccy's Go packages and commands, its bash launcher and libraries, the image sources, the
  supervisor plugins and ccy's documentation live here, under the module
  `github.com/LongTermSupport/lts-agentic-ccy`, with none of fedora-desktop's v1 bus.
- Every gate the code met in fedora-desktop runs here, none weaker (fedora-desktop Plan 00270
  `CI.md`).
- `v0.1.0` is released: binaries for linux/amd64 and linux/arm64, the payload tarball,
  `sha256sums.txt`, signed.
- fedora-desktop installs ccy from a pinned release (version and checksum) and loses no
  capability.
- ccy runs inside an LXC container in contained mode, proved and never assumed; a plain host
  refuses it.

## Non-Goals

- The v1 bus in any form: no v1 package, v1 parity test, v1 name or compatibility shim
  (fedora-desktop Plan 00270 Q4). Its removal from fedora-desktop is fedora-desktop Plan 00282.
- Porting the bash launcher to Go as part of the move. That is later work under its own plan.
- The desktop tools that stay in fedora-desktop (fedora-desktop Plan 00270 `INVENTORY.md`, the
  "stays" group).
- Migrating fedora-desktop's running LXC seats (fedora-desktop Plan 00270 Phase 6, queued there).

## Dependencies

- **fedora-desktop Plan 00270 Phase 1**: the boundary rule and every cross-boundary edge cut
  (there is no provisioner hook: `main.RootDir` became `internal/ccycheckout`, and its v1 use went
  with v1; `matrixclients`, `compactfloor` and `hostcheckout` from config, checkout-reading tests
  moved to `testdata/`, ccy-teams' v1 edges cut). Nothing is imported before the ratchet is
  empty. Done: the import is on `ci/import`, taken from fedora-desktop `d7c487b7011d`.
- **lts-agentic-go-kit `v0.1.0`**: ccy imports kit's leaves (`execx`, `term`, `ui`, `fsx`,
  `gitx`, the clock seam and the rest). Its release comes first.
- **lts-agentic-teamchat `v0.1.0`**: ccy-teams imports teamchat's public packages (`proto`,
  `paths`, `seat`, `status`, `state`, `matrix`, `declare`, `declare/hostvars`, `sweep`, `duty`,
  `member/...`, `host/lxc/...`). Its release comes second.
- **fedora-desktop Plan 00282** (v1 bus removal): independent of this import, which carries no
  v1 code either way. Where 00282 moves something v2 still borrows from v1's files (the Matrix
  client list among them), the import takes 00282's result, not the v1 original.
- **go-qa-ci**: v0.3.0 is pinned (`9261232`): every reusable workflow runs on `ubuntu-24.04` and
  `ubuntu-24.04-arm`, so a required check of a called workflow carries a runner suffix.
- **actions-qa-ci**: v0.4.0 is pinned (`a300cf2`). Its `arm64Runner` rule wants a job running
  steps on arm64 in every workflow that runs on a push or pull request, and its `requiredChecks`
  rule refuses a required check that names a matrix job, so a gate job carries the name.
- **fedora-desktop Plan 00266 C.2** (`lxc@<name>.service`): contained mode's restore order (Task 5.4).

## Tasks

### Phase 1: scaffolding (this repository, before any code)

- [x] ✅ **Task 1.1**: Base files, the Go module, go-qa-ci pinned by `qa/go.mod`
  (coverage floor 90 percent), the CI jobs, the strict hooks daemon and this plan workflow.
  `main` is protected: the six CI jobs required, signed commits, no force-push, no deletion.
  - Acceptance: CI green on `main`; `go -C qa tool go-qa --root .. run --no-fix` passes; the
    daemon passes `hooks-daemon health`.
- [x] ✅ **Task 1.2**: The arm64 pin bump, on `ci/go-qa-ci-reusable` with Task 1.3. go-qa-ci's arm64 tool pins are merged
  (its pull request 24, commit `8fcbc37`). Until this task, `go-qa (arm64)` runs the whole
  `go-qa run --ci` on release tools seeded by `ci.yml`, each archive checked against those
  `[checksums.linux_arm64]` sha256 pins. The task moves `qa/go.mod`'s go-qa-ci requirement and
  `GO_QA_CI_SHA` (public-safety.yml) to `8fcbc37` or later together, and deletes the seed step.
  - Acceptance: the arm64 job installs every tool through `go-qa install-tools` with no seed
    step, and both workflows are green on `ci/<topic>`.
- [x] ✅ **Task 1.3**: go-qa-ci's reusable workflows (go-qa-ci issue 23). When they
  land, the go-qa, cross-build, gitleaks and public-safety jobs are replaced by calls to them,
  pinned by sha, and the required check names in `.github/actions-qa-ci.yml` and the branch
  protection change in the same commit. Both workflows run on documentation-only pushes too.
  `public-safety.yml` (gitleaks and the denylist scan) runs in full on every push of any branch
  or tag and on every pull request, with no path filter. In both workflows each push runs in a
  concurrency group of its own (only runs of one pull request collapse), so a newer push never
  cancels or replaces a run and every commit `main` holds keeps its verdicts. `ci.yml` runs on
  pushes to `main`,
  `ci/**` and `release/**`, `v*` tags, pull requests and manual runs, and its `changes` gate
  picks how much runs: a docs-only change skips every other CI job (counted as passed), a code
  change runs go-qa's diff mode (the changed packages and their importers), and the full suite
  runs on a changed file under `.github/` or `qa/`, a root `go.mod`, `go.sum`, `go.work` or
  `go.work.sum`, or a `.golangci.*` file at any depth; on a tag push (`v*`); on a push to a
  `release/**` branch or a pull request from a `release/*` branch; and whenever there is no
  passed commit to measure from (a manual run, a `before` of all zeros, or a commit missing from
  the clone).
  They run under two `actionsqaci.docsOnlyPush` exceptions (the owner's decision,
  [lts-agentic-go-kit issue 2](https://github.com/LongTermSupport/lts-agentic-go-kit/issues/2));
  if an actions-qa-ci release reads `docsOnly.exempt`, they become exempt entries in the same
  change.
  - Built on `ci/go-qa-ci-reusable`, pinned at go-qa-ci `62e7338` (its pull request 31) in every
    `uses:`, `go-qa-ci-ref` and `qa/go.mod`, which also does Task 1.2 (no seed step). A called
    job reports as `<caller job> / <inner job>`, so every required name but `actions-qa-ci`
    changes; `.github/actions-qa-ci.yml` lists the new ones. `main` moves once the owner has set
    the protection to them.
  - Acceptance: a run on `ci/<topic>` is green, `actions-qa-ci` reports nothing, and the branch
    protection requires the new check names (compared with `actions-qa check --online`).
  - Evidence: `main` (`46de99f`) holds `ci.yml` and `public-safety.yml` calling go-qa-ci's
    reusable workflows at `62e7338` (the `ci/go-qa-ci-reusable` tip `1820532` is an ancestor of
    `main`, and its CI and Public safety runs passed). Branch protection on `main` requires
    exactly the eight check names `.github/actions-qa-ci.yml` lists (`go-qa / Scope`,
    `go-qa / go-qa (ubuntu-24.04)`, `go-qa / go-qa (ubuntu-24.04-arm)`, `cross-build / Scope`,
    `cross-build / Cross build`, `actions-qa-ci`, `public-safety / Secret scan (gitleaks)`,
    `public-safety / Denylist scan (tree and history)`), with signed commits required and force
    pushes and deletions refused, read from the branch protection API; `actions-qa check --online` itself needs a token and was not run.
- [ ] 🔄 **Task 1.4**: The project gates that travel with ccy: a nested `qa` module with a
  driver (`qa/driver`, go-qa-ci's `[analyzers]`) holding the ccy project rules (the 22 rows of
  fedora-desktop Plan 00270's `rule-scopes.tsv` with scope `ccy`, which need no imported
  code), and the bash-limits gate with its ratchet allowlist for the bash launcher. Each rule
  arrives with its red/green proof. The `ccyversionbase`, `lxcattach` and `nokill` gates are
  commands over fedora-desktop's tree, not analyzers: they travel with the import (Task 2.1).
  - Acceptance: each rule's `analysistest` proof passes; a fixture of each class fails the gate;
    `go-qa rules` lists every rule with a page.
  - Built: `qa/rules` (the 22 analyzers, each with its `analysistest` fixture, copied from
    fedora-desktop where each was red on its defect first), `qa/driver`, `qa/seattext` (the
    shapes `project_seat_number_text` judges), and `qa/bashlimits` with `qa/cmd/qa-bash-limits`
    and their plumbing over the empty `qa/bash-limits.allowlist` (Q3: each repository copies the
    gates first). The 22 rules run now (the analyzers stage).
  - Open: the `bash-limits` stage is written but not wired (commented in `qa/go-qa.toml`). Run
    over this repository it reports `CLAUDE/Plan/mkplan.bash` (1117 lines): the gate exempts a
    daemon-owned file only while a hooks-daemon upgrade commit names it in `UPGRADE_METADATA`, and
    this repository's install commit carries none. Wire it once a daemon upgrade commit names the
    file, or the owner decides to allowlist it (which cannot pass the first pull request: a base
    with no allowlist accepts only an empty one).

### Phase 2: import (fedora-desktop Plan 00270 Task 4.1)

- [ ] ⬜ **Task 2.1**: Clean import, no history. fedora-desktop's plan-folder `extract.bash ccy`
  copies ccy's paths at one named fedora-desktop commit into a clone of this repository: the Go
  packages and commands of `INVENTORY.md`'s ccy group, `files/var/local/claude-yolo/`,
  `files/opt/claude-yolo/` (less teamchat's optional tree), `docs/ccy*.md`. It fails before any
  commit if gitleaks or the private-names scan finds anything, or if the tree holds a v1 package,
  a v1 parity test (`bus/pycompat`, `pingbus/pyjson`) or a v1 name. The tree is committed as one
  commit whose message names the source sha, on `ci/import`.
  - Acceptance: the import commit names the source sha; CI's gitleaks and denylist jobs pass on
    it; a search of the tree for each v1 package and name finds nothing.
- [ ] ⬜ **Task 2.2**: The module path and imports. A Go tool over `go/ast` (never text
  substitution) rewrites every import of `github.com/LongTermSupport/fedora-desktop/src-go/...` to
  this module, to kit's or to teamchat's, by one mapping table, and fails on an import the table
  does not map. The same tool serves fedora-desktop's switch-over (fedora-desktop Plan 00270
  Task 2.5). kit and teamchat are required at their pinned `v0.1.0`.
  - Acceptance: `go build ./...` and `go vet ./...` pass; `go list -deps ./...` names no
    fedora-desktop package; the tool's tests prove a mapped and an unmapped import.
- [x] ✅ **Task 2.3**: `HANDOVER.md` in this plan's folder: the fedora-desktop commit sha the
  code was taken from, each source path and where it landed, and the commands that read a file's
  earlier history in a fedora-desktop clone (`git log --follow <sha> -- <path>`,
  `git blame <sha> -- <path>`).
  - Acceptance: every path in the import appears in the table; each command, run in a
    fedora-desktop clone at the named sha, prints that path's history.
- [ ] ⬜ **Task 2.4**: Every gate green on the imported code: go-qa on both architectures, the
  tagged stages (`ccyteamstest`, `difftest`) as `[[stage]]` entries, the cross build of every
  command, the bash-limits gate, the coverage floor of 90 percent, and the help detector over
  `cmd/`. `qa/go-qa.toml` gains them in the same commit as the code they judge.
  - Acceptance: CI green on `ci/import`; `main` fast-forwarded to it.
- [ ] ⬜ **Task 2.5**: A seat never runs unguarded silently ([ccy issue 124](https://github.com/LongTermSupport/lts-agentic-ccy/issues/124)).
  The supervisor decision is `internal/ccystart` (`ccystart.go`, the "Supervisor:" block): with no
  `.claude/ccy/claude-supervise.py`, a launch without `--teams` prints "not present … UNGUARDED"
  and starts claude anyway. Step (1) below is released (0.1.13); step (2) is open.
  Done in the import's own commit series (after Task 2.1), in two steps. (1) Fail closed: a launch
  with `--teams` and no supervisor stops with an error naming `ccy.deploy_supervisor: true` and the
  opt-out; `CCY_NO_SUPERVISOR=1` stays the one explicit way to run unsupervised, and a plain
  non-team launch keeps today's notice. (2) The image ships a default supervisor that a project's
  own copy overrides, so a project that ships none is still supervised; step (1) then only fires
  when the image has none. Step (1) is enough to close the issue alone; (2) removes the need for
  each project to track the deployed file.
  - Acceptance: a team launch in a project with no supervisor refuses with the message (test:
    `start_test.go` case beside the existing supervisor cases, a fake project dir without the
    file); the same launch with `CCY_NO_SUPERVISOR=1` runs, and the "Supervisor: off" line says it
    was asked for; a project that ships the file is unchanged; the changelog and `docs/ccy*.md`
    say what happens with no project supervisor.
- [x] ✅ **Task 2.6**: `docs/ccy.md` links to files this repository does not hold point at
  fedora-desktop at a fixed commit, to be re-pointed on purpose when those files move.
  `docs-qa --sweep` went from 20 findings to none.
- [x] ✅ **Task 2.7**: A dead anchor the sweep does not see (it checks files, not headings).
  `docs/ccy.md` links `../CLAUDE/QA.md#ccy-container-default-pids-limit`; this repository's
  `CLAUDE/QA.md` has no such heading. The heading is in fedora-desktop's `CLAUDE/QA.md` at the
  commit of task 2.6, the target to point it at. It is the first case of a check of anchors.
  - The check: the `doc-links` stage (`qa/doclinks`). It newly refuses, in tracked markdown, a
    relative link to a file or directory that is not tracked, and a `#anchor` with no such heading
    in a markdown target. Not judged: links written in a plan's `JOURNAL/`, under `.claude/` and
    under `CLAUDE/core/` (each a named `-skip` in `qa/go-qa.toml`), URLs with a scheme, anchors into
    files that are not markdown, and HTML `href` and `src` attributes.
  - What an unchecked journal link costs: a dead link written in a plan's `JOURNAL/` is reported
    by no stage, so a reader following it finds nothing. Plan files and indexes are judged. Judged
    once with the whole of `CLAUDE/Plan/` in (CI 52273379049): 134 relative links in 279 files,
    no finding.
  - First run, the stage alone: red on two anchors, 74 relative links in 22 files:
    `../CLAUDE/QA.md#ccy-container-default-pids-limit` in `docs/ccy.md` and
    `../CLAUDE/QA.md#ccy-image-sources` in `docs/ccy-changelog.md`. Both are URLs now, so the
    stage judges 72 relative links. A heading in the test's own fixture linked a file the fixture
    did not hold; the stage's rule, run by the tests, caught it.
  - Proved on a branch that carries `qa/`; the docs-only push is task 2.8, open.
- [ ] ⬜ **Task 2.8**: Docs-only runs carry the `doc-links` stage.
  At go-qa-ci v0.14.0 they do not: the reusable workflow's docs-only mode names its tools with
  `-t` (`record`, `suppression`, `summary`, `docs`, `ci`), and a named selection takes no other
  project stage. So a link that dies by a docs-only change passes there, and fails the next run
  that has code in it.
  - The way: go-qa-ci lets a project stage mark itself to run on docs-only runs, then the pin here
    is bumped and `doc-links` carries the mark.
  - Acceptance: a branch off `main`, once the stage is there, with a plant of one dead link in a
    docs file, red on both architectures by the stage's own message, then a revert whose tree
    equals the tree before the plant.

`doc-links` cases found by a second reading of `b5f6c4cd5` (line numbers as of that commit). Each
change of behaviour in 2.9 to 2.14 has a fixture that is red first; 2.15 and 2.16 add tests of
behaviour already there. Files are under `qa/doclinks/` unless said.

- [ ] ⬜ **Task 2.9**: `markdown.go` `parse` (58-64): after a fence that is never closed, no link is
  judged and nothing says so. It should report the unclosed fence.
- [ ] ⬜ **Task 2.10**: `doclinks.go` `scheme` (31): a relative target whose first segment is shaped
  like a scheme (`notes:v2.md`) is taken for a URL and passes. It should be refused.
- [ ] ⬜ **Task 2.11**: `doclinks.go` (97-101, 205-208): a skip that covers no markdown file, as a
  mistyped prefix does, passes with a count of 0, and no test holds that. It should be refused,
  once every skip in the stage is shown to count above 0.
- [ ] ⬜ **Task 2.12**: `markdown.go` `parse` (68): an inline link in an indented code block, or in a
  fence inside a quote, is judged. It should not be.
- [ ] ⬜ **Task 2.13**: `markdown.go` `atxHeading` (36): a heading inside a quote or on a list
  marker's line, and an HTML `id` anchor, give no anchor, so a link to one is called dead. They
  should give it.
- [ ] ⬜ **Task 2.14**: `doclinks.go` (182-185): a link through a tracked symlink to a directory, or
  into a submodule, would be called not tracked (the repository has neither). It should pass.
- [ ] ⬜ **Task 2.15**: `doclinks.go` (192): anchors are compared by case and the package doc does
  not say so. It should say it, with a case for it.
- [ ] ⬜ **Task 2.16**: `qa/cmd/qa-doc-links/main.go` has no test: the flags, the refused argument,
  a closed stdout, a failing `git`. It should have one for each.
- [x] ✅ **Task 2.17**: "HTML `href` and `src` are not judged" has its case in `TestPasses`, which
  records behaviour the stage already had. The skip reason for `.claude/` holds: its markdown came
  with the daemon install and its upgrades (`2978e0a57`, `acda2f2c3`, `0654df3bb`), none of it the
  project's own. The 8 files in `.claude/rules/` are the 8 rules the daemon's
  `install/directory_role_rules.py` deploys, and the 3 markdown files of the `docs-qa` and
  `docs-optimise` skills equal the daemon's bundled ones (v3.88.10). What a docs-only run does rests on go-qa-ci
  and stays task 2.8.

### Phase 3: release (fedora-desktop Plan 00270 Task 4.2)

- [ ] 🔄 **Task 3.1**: A release workflow on a `vX.Y.Z` tag: every command built for linux/amd64
  and linux/arm64 with `-trimpath -buildvcs=false` and the release linked into
  `version.release`, `ccy-<version>.tar.gz` of the image sources, bash launcher and plugins,
  `sha256sums.txt` over all of them, a signature with the release key, all attached to a GitHub
  release. Third-party actions pinned by sha; the job refuses a tag whose commit `main` does not
  hold or whose CI did not pass. Before anything is signed, each architecture's binaries run on a
  runner of that architecture (ubuntu-24.04-arm for arm64) and must answer `--version` with the
  tag: arm64 is the primary deployment target, so it is executed, not only cross-compiled.
  That makes a contract of every command under `cmd/`: `--version` prints `version.String()` on
  stdout and exits 0, with no other effect, and a test per command proves it. The imported
  commands do not meet it yet (`claude-yolo` hands `--version` to its bash launcher and links
  `main.Version`; the others have no such flag); they are brought to it before the first tag,
  with Task 3.2 joining `main.Version` to `version.release`.
  - Acceptance: a dry run on a `ci/` branch builds every artefact for both architectures;
    `sha256sum -c sha256sums.txt` passes; the signature verifies with the published key.
  - Written: `.github/workflows/release.yml`, run by a tag push only. It fails until the import
    brings `cmd/`, `files/` and `docs/`, and until the owner sets the repository secret
    `RELEASE_SIGNING_KEY`. The dry run waits for the import (Task 2.1).
- [x] ✅ **Task 3.2**: `CCY_VERSION` becomes the release tag. The version-bump rule (a change to
  the image sources needs a version bump) moves here as a project rule against the last tag.
  - Acceptance: the rule's proof fails a fixture change to the image sources without a bump.
  - Done: `CCY_VERSION` is the release number (v0.1.1 when this was done); `qa/imagebump` and the
    `image-version-bump` stage fail an image-source change under the last tag's number, proved on a
    real git repository.
- [ ] ⬜ **Task 3.3**: Tag `v0.1.0` (the owner tags, or approves the tag).
  - Acceptance: the GitHub release holds the binaries for both architectures, the tarball,
    `sha256sums.txt` and the signature; each checksum and the signature verify.

### Phase 4: fedora-desktop consumes the release (fedora-desktop Plan 00270 Task 4.3)

- [ ] ⬜ **Task 4.1**: What fedora-desktop needs from here, delivered here: the config values that
  replace fedora-desktop paths (`hostcheckout`, `compactfloor`, the Matrix client list as embedded
  data), and the library packages two desktop tools import (`ccyenv`, `matrixclients`) documented
  as stable. There is no provisioner hook (fedora-desktop Plan 00270 Task 1.2): the checkout root
  is `internal/ccycheckout`.
  - Acceptance: each value has a default here and a test of the override; no package reads a
    fedora-desktop path.
- [ ] ⬜ **Task 4.2**: fedora-desktop's `play-claude-yolo.yml` and the freeze plays install the
  pinned release (version and sha256 both pinned) in place of the checkout copy, and the desktop
  tools `require` this module at the tag. That work is fedora-desktop's; this repository answers
  any defect it finds with a patch release.
  - Acceptance (as fedora-desktop Plan 00270 Task 4.3): every ccy verb, every ccy-teams verb, the
    supervisor, restore across a reboot and the network policy pass the same checks as before the
    move, on F44 and F44-arm. fedora-desktop's plain deletion commit of the old tree follows.

### Phase 5: contained mode (fedora-desktop Plan 00270 Phase 5, issue 441)

The design is fedora-desktop Plan 00270 `DESIGN-contained-mode.md`; it moves into this
repository's `docs/` with the code.

- [ ] ⬜ **Task 5.1**: The launch seam `podman | contained`. Above it, supervisor, registry,
  restore, conversation and teams are shared code with no branch on the seam.
  - Acceptance: a test runs the shared path through a fake of each side; the podman path's
    existing tests pass unchanged.
- [ ] ⬜ **Task 5.2**: The three-part proof (the kernel says container, the namespaces say
  container, the host vouches by a locked read-only bind mount) and its refusal, test-first, with
  a fixture per failing check. No variable or flag turns contained mode on or skips a check.
  - Acceptance: each fixture fails with its own reason; a plain-host fixture refuses; only all
    three passing starts contained mode.
- [ ] ⬜ **Task 5.3**: The inside network probe (a refused-range connect must fail, an
  allow-listed host must answer) and the tool inventory manifest, read by the image build and by
  `ccy doctor --contained`. The host-side nftables on the container's veth is fedora-desktop's
  play (its Q7).
  - Acceptance: a missing tool and a reachable refused range each make contained mode refuse,
    naming the cause.
- [ ] ⬜ **Task 5.4**: The in-container `ccy-restore.service`, ordered after
  `lxc@<name>.service`, resuming each session by conversation id.
  - Acceptance: a test container's sessions come back after a reboot with their recorded
    conversations.

## Success Criteria

- [ ] CI green on `main` for both architectures, every gate of fedora-desktop Plan 00270 `CI.md`
  present.
- [ ] `v0.1.0` released, signed, with checksums, for linux/amd64 and linux/arm64.
- [ ] No v1 bus code, test or name in the tree.
- [ ] fedora-desktop installs ccy from the pinned release with no capability lost.
- [ ] Contained mode runs in an LXC container, and a plain host refuses it with the reason.

## Delivery & Milestones

<!-- Curated milestones + delivery commit hashes only (git is the SSoT for
     "when" — do not add dates). The blow-by-blow activity log lives in
     JOURNAL/YYYY-MM-DD/<entry>.md — see CLAUDE/PlanJournalling.md. -->

- Scaffolding (Task 1.1): `3bc8cdc` base files, `cfa062c` Go module, `0575523` CI, `2978e0a` hooks daemon, `85e28d6` plan workflow layer
