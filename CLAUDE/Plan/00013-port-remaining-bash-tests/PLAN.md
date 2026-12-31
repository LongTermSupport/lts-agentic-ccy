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
- [x] ✅ **Task 1.6**: the residual cases of relabel-preflight and token-mode that the existing Go
  tests did not carry.
  - relabel-preflight: `relabelpreflight_test.go` (`workspace_relabel_preflight` and the launcher's
    call of it); `relabel_foreign_owner_args` was already ported (`internal/engine/relabel_test.go`).
  - token-mode: `tokenmode_test.go` runs the real `select_token`, `create_token`, `validate_token`,
    `lib/token-usable.bash` and the expiry helpers: container and host pool cases, the menu ending
    on end of input and bounded retries, a token with no usage left refused, a token mode naming the
    token and how to launch, `--create-token` with nobody to answer, usage errors, `validate_token`
    never reading a check that could not run as invalid, `create_token` discarding only a refused
    token, the expiry-stamp boundary and the colours. Fixtures only; no token value is read.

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
- [x] ✅ **Task 2.3**: container-menus, compose-restore, lifecycle, launch-args-capture,
  network-version-probes, network-disconnect.
  - Ported by the go-kit worker seat, on `ci/port-tier3` (the branch cap): launch-args-capture
    (`launchargs_test.go`: cc's two capture lines read from its source, and the library's real
    `ccy_tmux_insulate` in a pseudo-terminal; 10 mutants killed). The drivers the script kept in
    fedora-desktop's `scripts/lib` are constants of the test.
    network-version-probes (`networkprobes_test.go`: the real Go front, built, behind a fake
    podman and curl, and the launcher's own update function and network block cut out of it; 6
    mutants of the front and launcher killed).
    lifecycle (`lifecyclelib_test.go`, and the deadline cases added to `restarthandler_test.go`):
    the real library, the registry's flag classes and the launcher and image wiring; 21 of 23
    mutants killed, the other two equivalent. Left in fedora-desktop: the playbook and release-pin
    checks at the end of the script.
    network-disconnect (`networkdisconnect_test.go`: the real `network-management.bash`, the
    session registry and the built Go front, behind a stub container engine that answers only
    the exact inspect templates the library sends; every case judges the saved default, the
    Quick Launch config and the restore records as well as the engine calls).
    container-menus (`containermenus_test.go`: the real docker-health and docker-network-cleanup
    libraries and the built Go front behind a fake podman and docker, and the launcher's wiring
    read from its source; 14 library mutants killed, four of them after cases that make one
    listing fail while the others succeed).
    compose-restore (`composerestore_test.go`: the real network-management, ssh-handling and
    unattended-stop libraries and the real `ccy-teams` built with its test tag, in a pseudo-terminal
    where a person answers; the launcher's argument loop and network block cut out of it and run;
    the guard-per-question rule is a Go function proved by removing each guard in turn; 16 library
    mutants killed).

### Phase 3: Tier 3, reboot and session machinery

- [x] ✅ **Task 3.1** (claimed: the go-kit worker seat, on `ci/port-tier3`): for each script that drives a Go binary already here (`ccy-sessions`,
  `ccy-teams`, `claude-yolo`), check what its Go tests already carry; port only the integration
  cases.
- [x] ✅ **Task 3.2** (claimed, same branch): session-registry, restart-request, restore-askpass, tmux-targets,
  sessions-take-over, sessions-reboot, info-flags, token-usage-output, token-usage-command,
  agent-bus, teams, teams-command, cc-teams, agent-browser-session-guard and the two Python helpers.
  - Ported: token-usage-output (`tokenusageoutput_test.go`), agent-bus (`agentbus_test.go`),
    info-flags' checkout cases (`infoflags_test.go`; its pinned-release and play checks stay in
    fedora-desktop), restore-askpass (`restoreaskpass_test.go`; its play and drop-in checks stay).
  - token-usage-command: the Go front's tests (`tokenusage_test.go`) already carry its figures,
    JSON, cache, shadow and option cases; the bash-only remainder, the launcher's shadow warning
    and the menu's cache priming, is `tokenusagecache_test.go`.
  - session-registry: the registry, restore manifest, replay filter, transcript and prompt-table
    cases already have Go tests with bash parity (`internal/registry`, `internal/restore`,
    `internal/ccyguards`, `internal/screen`); the remainder, the every-prompt-is-registered sweep,
    `ccy_registry_wants_restore` and the bash registry directory, is `promptsweep_test.go`.
  - restart-request: `restartlib_test.go` (the library), `restarthandler_test.go` (the launcher's
    own handler lifted out and driven with stubs and the built front) and `restartwiring_test.go`
    (the launcher's parser, prompt gates and call sites).
  - sessions-take-over: `takeover_test.go` (the tmux-session library and the real picker under a
    fake tmux and fake fzf).
  - agent-browser-session-guard: `browserguard_test.go` (the real guard against a fake
    agent-browser, and the Dockerfile wiring).
  - cc-teams: `ccteams_test.go` (the library against a fake agent-bus and ccy-teams, cc's deny
    rules, the command line). Not ported, fedora-desktop's own: the Matrix client list, the
    pingbus config and the play file.
  - teams, library part: `agentbusseats_test.go` (lib/agent-bus-seats.bash and
    lib/agent-bus-membership.bash, including a closed terminal and mashed Ctrl-C against the
    launcher's own cleanup). `teamsreplay_test.go` holds restart and restore keeping --teams and
    the re-attach offer; `teamslaunch_test.go` the real launcher's refusals before anything runs;
    `quicksummary_test.go` the Quick Launch summary loop, the deferred token step and the headless
    key check; `quicklaunch_test.go` and `quickteam_test.go` the headless Quick Launch (saved
    choices, pins), the saved team, the saved file's format and an unreadable or malformed file,
    against the real Go front; `teamswiring_test.go` the launcher's wiring (order of the take, the
    rewrite and the chooser, the cleanup's traps). The token modes are in `tokenmode_test.go`.
    Not ported, fedora-desktop's own: the play and release-pin greps. The script is done.
  - tmux-targets: `tmuxtargets_test.go` drives a real tmux server on a socket directory of its
    own (CI installs tmux; a missing tmux fails the test, it does not skip). Every `-t`/`-s`
    target is read out of `lib/tmux-session.bash` and run on that server; the bare `=name` pane form
    must be refused; the launcher's session-name probe runs from real panes (its own, the registry
    trampoline's child, a shell inside the pane, a pane of another server); words ending in `;`
    reach tmux as words; the built `ccy-sessions` lists, verifies a restore and sets going on the
    real server. Mutation proof: 8 library mutants killed. The script's last case, which re-runs the
    `RealTmux` tests of `internal/tmuxccy`, is those tests themselves. Found: those tests call
    `t.Skip` when tmux is missing, which skips a check that should fail; left for its own detector.
  - ssh_agent_filter.py, one of the two Python helpers: `sshagentfilter_test.go` and
    `sshagentfilterwire_test.go` run the real helper in front of a real ssh-agent (and a scripted
    one for what a real agent never sends), speaking the agent protocol raw where ssh-add cannot.
    The Python unit cases of the protocol's internals are covered through that behaviour.
  - chooser-texts, the other Python helper on the ranking, stays in fedora-desktop: it is a rule
    that reads fedora-desktop's own docs, plans and usage texts for a false sentence about the
    team chooser, so it has nothing here to run against.
  - ccy_lifecycle.py, the helper on the ranking that ships here: `ccylifecycle_test.go` drives the real module
    through a small standard-library driver with a fake of the supervisor's API (the cases of the
    Python unit tests: contract, configuration, maximum age, persisted clock, concurrent
    containers, pruning, deadline, first-join relaunch). Not ported: the cases that load the
    plugin through the hooks daemon's own supervisor harness, which stay with the daemon.
    Found while porting, not fixed here because it is production code and needs its detector
    first: a first-join `relaunch.json` that is a directory makes `on_idle` raise
    `IsADirectoryError`, because `os.fdopen` runs before the regular-file check, though the module
    says such a request is ignored. The test leaves that case out until it is fixed.
    Mutation proof: 33 mutants of the module, 31 killed; the two equivalent ones are the
    explicit `fchmod` (mkstemp already creates 0600) and the regular-file check (a non-regular
    file reads as no JSON anyway).
  - sessions-reboot: `internal/sessions` already carries its sections one for one (reboot, notify,
    countdown, withdrawal, verify-restore, set-going). The sections from "shutdown-with-update"
    on test fedora-desktop's own `reboot-with-update` wrapper and its sudoers rule, which stay.
  - teams-command: the Go binary's own package tests under `internal/teams` carry its sections
    (the table, the picker, sudo and a person's password, backup and restore, shutdown, create,
    the start-up update offer, apply and remove); a bash port of its fakes would repeat them.
    Recorded for the review to confirm; nothing further to port unless it names a gap.
  - Task 3.1 gap check, section by section by header and by spot-checking the sentences each
    section asserts: `ccy-sessions` (reboot, take-over) and `ccy-teams` (teams-command: usage, list,
    picker, sudo and password, help, backup and restore, shutdown, create, no teams, a checkout no
    team covers, the update offer, apply and remove) are carried by `internal/sessions`,
    `internal/teams/...` and `cmd/ccy-teams`; the integration cases of `claude-yolo` are the
    launcher ports above. A section found to assert a sentence no Go test carries is a gap for the
    review to name.

### Phase 4: Held until their precondition

- [ ] ⬜ **Task 4.1**: image-build-lock, which fedora-desktop's plan keeps until the ccy import.
  - Ported on `ci/port-tier3` as `internal/ccylaunch/imagebuildlock_test.go`: the lock, its record
    and the wait, the re-check under the lock, the self-prune and the launcher's own project build
    and in-place update (lifted from the launcher), with real racing bash launches against a fake
    engine. 17 mutants of `image-build-lock.bash`, `image-build-prune.bash` and `image-build.bash`
    are all killed. Not ported: the Ansible play's argv checks and the checkout's image-source-paths
    and git-hook keys (fedora-desktop's), and the `--build-lock` section (`buildlock_test.go`). The
    coordinator lifted the hold: the fedora-desktop deletion does not wait, as those suites test
    its old copy, not what ccy releases, and history keeps them.
  - container-version-hook, the RANKING check: not a port. The gate it tests, a changed image
    source with no version bump and a launcher requiring a version the image does not carry, is
    ccy's own QA rule in `qa/imagebump` (`container_test.go`, `imagebump_test.go`, and
    `realgit_test.go` on a real repository), and the build-context coverage is `qa/buildercontext`.
    The Dockerfile label against the launcher's required version is also a case of
    `lifecyclelib_test.go`.
- [ ] ⬜ **Task 4.2**: the independent mutation review of the ports, run later against the suites
  as history keeps them.

## Success Criteria

- [ ] Every row of [RANKING.md](RANKING.md) is ported, named as staying in fedora-desktop, or
  recorded as not a test.
- [ ] Each port has passed an independent mutation review (Task 4.2): each reviewer's surviving
  mutants are closed in a batch and the reviewer reruns them. It holds no deletion back.

## Delivery & Milestones

- Task 1.1 is the first commit of `ci/port-tier1`.
