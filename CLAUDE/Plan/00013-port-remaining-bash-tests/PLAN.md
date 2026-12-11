# Plan 00013: port remaining bash tests

**Status**: In Progress
**Created**: 2026-12-11
**Owner**: dev
**Priority**: Medium

## Overview

fedora-desktop's Plan 00270 moves ccy out of that repository. Its tests that exercise ccy are not
imported with the trees: each is ported to Go here first, and fedora-desktop deletes its bash copy
afterwards, in the commit that deletes its in-tree ccy copy (its Task 4.3). Five were ported
before this plan (rootless-guard, selinux-verdict, git-signing, container-limits, agent-choice) and
nine more already have a Go test here that cites the script. This plan records the rest, in the
order [RANKING.md](RANKING.md) gives, so the work survives whoever does it.

Method, for every port: the Go test runs the real bash library (or the real Go front) through
`runBash` or the `allowedWorld` helper, never a copy of its logic; it is written before any change
to the code; every guarded string of the code under test is mutated once, and each mutant must turn
the tests red (a mutant that does not compile is not a kill); then the full gate runs on a fresh
clone. A test never reads a token or `ccy.env.local` value: fixtures hold placeholders. One `ci/`
branch per batch, reviewed before it lands.

## Goals

- Every ccy-side case of each script in [RANKING.md](RANKING.md) has a Go test here at parity,
  with mutation proof.
- Cases that belong to fedora-desktop (its plays, templates, drop-ins, its pre-commit hook) are
  named as staying there, and are not ported.

## Non-Goals

- Changing the launcher, entrypoint or any library to make a test easier. A defect a port finds is
  filed as an issue.
- Deleting anything in fedora-desktop: that repository's owner does it, in its Task 4.3.

## Tasks

### Phase 1: Tier 1, small tests guarding a silent or leaking failure

- [x] ✅ **Task 1.1**: gitignore-safety (`check_ccy_gitignore_safety`): `gitignoresafety_test.go`.
- [x] ✅ **Task 1.2**: git-preflight: `gitpreflight_test.go`.
- [x] ✅ **Task 1.3**: project-env: `projectenv_test.go`.
- [x] ✅ **Task 1.4**: flag-check: `flagcheck_test.go`.
- [x] ✅ **Task 1.5**: build-failure-prompt: `buildfailureprompt_test.go`.
- [ ] ⬜ **Task 1.6**: the residual cases of relabel-preflight and token-mode that the existing Go
  tests do not carry. Inventory, from the bash sections against the Go tests that cite them:
  - relabel-preflight: `relabel_foreign_owner_args` is ported (`internal/engine/relabel_test.go`);
    `workspace_relabel_preflight` and the launcher's call of it are not.
  - token-mode: the expiry-stamp boundary, the expiry colours and the pool cases are ported
    (`internal/tokens`); not ported: container mode never launching without a named token, the host
    mode short-circuit and its main case, the menu ending on end of input and bounded retries, a token
    with no usage left being refused (`lib/token-usable.bash`), a token mode ending by naming the token
    and how to launch with it, its first line naming the token once, `--create-token` with nobody to
    answer, usage errors, `validate_token` never reading a check that could not run as invalid, and
    `create_token` discarding only a refused token. Read each section before porting it: some may be
    carried by Go tests that do not cite the script.

### Phase 2: Tier 2, security and data

- [x] ✅ **Task 2.1**: token-handoff: `tokenhandoff_test.go` (the library) and
  `tokenhandoff_launcher_test.go` (the launcher's use of it). 14 guarded strings mutated, all
  killed; the regexp's trailing `$` is unreachable (`${file%/token}` plus the known-base check
  refuse a longer name first), so it has no mutant.
- [x] ✅ **Task 2.2**: ssh-handling, in two batches.
  - [x] Batch 1: alias resolution, remote host and owner/repo parsing, alias detection, the stanza
    and its exports, `ssh_agent_usable`, the identity probe (attended and unattended),
    `github_identity_is_deploy_key`: `sshaliases_test.go`. 25 guarded strings mutated; 24 killed,
    one equivalent (an empty host is refused anyway, because `ssh -G` then names no GitHub host).
  - [x] Batch 2: the key menu (`sshmenu_test.go`, 22 guarded strings mutated, all killed); the
    askpass supply and its discard (`sshaskpass_test.go`, 19 mutated, 17 killed, two equivalent:
    a later guard refuses the same input); the one-key agent probe, its mounts, the refused
    forwarded key and the unattended 443-fallback stop (`sshbuild_test.go`, 15 mutated, all
    killed). The bash suite's host-key fetch block needs no port: that step is now the Go helper
    `ccy-pin-host-keys`, tested in `internal/hostkeys`.
- [ ] ⬜ **Task 2.3**: container-menus, compose-restore, lifecycle, launch-args-capture,
  network-version-probes, network-disconnect.

### Phase 3: Tier 3, reboot and session machinery

- [ ] ⬜ **Task 3.1**: for each script that drives a Go binary already here (`ccy-sessions`,
  `ccy-teams`, `claude-yolo`), check what its Go tests already carry; port only the integration
  cases.
- [ ] ⬜ **Task 3.2** (claimed on `ci/port-tier2`: session-registry, restart-request,
  restore-askpass; tmux-targets is ported on `ci/port-tier3`). restore-askpass is ported:
  `restoreaskpass_test.go`, 26 guarded strings mutated across the libraries, entrypoint and
  launcher, all killed; its restore section is covered by `internal/sessions`, and its playbook and
  drop-in checks stay with the playbook. Open: session-registry, restart-request, restore-askpass, tmux-targets,
  sessions-take-over, sessions-reboot, info-flags, token-usage-output, token-usage-command,
  agent-bus, teams, teams-command, cc-teams, agent-browser-session-guard and the two Python helpers.

### Phase 4: Held until their precondition

- [ ] ⬜ **Task 4.1**: image-build-lock, which fedora-desktop's plan keeps until the ccy import.

## Success Criteria

- [ ] Every row of [RANKING.md](RANKING.md) is ported, named as staying in fedora-desktop, or
  recorded as not a test.

## Delivery & Milestones

- Task 1.1 is the first commit of `ci/port-tier1`.
