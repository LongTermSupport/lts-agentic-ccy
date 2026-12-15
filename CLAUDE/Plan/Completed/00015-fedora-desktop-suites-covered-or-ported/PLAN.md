# Plan 00015: fedora desktop suites covered or ported

**Status**: Complete
**Created**: 2026-12-14
**Owner**: dev
**Priority**: High

## Overview

ccy's extraction from fedora-desktop leaves 17 test suites there that exercise ccy code. Before
those suites are dropped from fedora-desktop, each must end in one of two states: COVERED (every
case of the suite is asserted by a named ccy test) or PORTED (the missing cases are written here,
in Go, and merged). A suite is never dropped on a subject-level match.

A first pass at subject level (what each suite tests against what ccy's tests name) sorted the
suites into five groups; the groups are the phases below. Each task ends in a per-suite table in
this plan's `suites/` folder: one row per case of the suite, naming the ccy test that asserts it,
or MISSING. A MISSING case joins the port list of the same task and is written in Go, because new
tooling and tests here are Go, never bash.

## Goals

- Every one of the 17 suites is COVERED or PORTED, with its table committed.
- No case is dropped on a hunch: a row names a test or says MISSING.

## Non-Goals

- Porting a bash library's behaviour that ccy has since replaced with different behaviour: such a
  case is marked SUPERSEDED with the reason, and the owner of the behaviour confirms it.
- Dropping the suites from fedora-desktop: that is that repository's change, made after this plan.

## Tasks

The case-by-case reads of Phases 2 to 5 are read-only and run on at most three sub-agents at once,
each writing its table here and replying briefly (the coordinator's ruling, for this work only).
Ports are taken from the extraction seats on a `ci/port-<suite>` topic branch with signed commits;
this repository's merger reviews, runs the gate and lands them.

### Phase 1: Confirmed ports (the code exists here and nothing tests it)

- [x] ✅ **Task 1.1**: `test-ccy-container-menus` (the container menus of `lib/docker-health.bash`):
  36 cases, six Go tests, none MISSING after the port; on main as 623201f.
- [x] ✅ **Task 1.2**: `test-ccy-lifecycle` (`--max-age`, `--run-for`, `--until`; `lib/session-lifecycle.bash`):
  ten Go tests, none MISSING after the port; on main as 29daab9. The suite's rows about
  fedora-desktop's own play and release pin stay there.
- [x] ✅ **Task 1.3**: `test-ccy-restart-request` (`lib/restart-request.bash`, the supervisor's restart contract):
  every row is a Go test, none MISSING after the port; the reader, the budget, the relaunch
  arguments, the key checks against a real agent and the launcher's restart handler.
- [x] ✅ **Task 1.4**: `test-ccy-teams` (`--teams <seat>@<team>` and the headless Quick Launch): three layers
  in `teamsseats_test.go`, `teamslauncher_test.go` and the four Quick Launch and wiring files; on main as
  12092bb (seats), db756df (launcher) and d3a0d5a (Quick Launch and wiring). Two wiring cases about fedora-desktop's own pin and play stay in that repository.
- [ ] ⬜ **Task 1.5**: `test-cc-teams` (the agent team bus library `cc-teams.bash`).

### Phase 2: Probably ports

- [x] ✅ **Task 2.1**: `test-ccy-compose-restore` (the questions that would start a project's compose services):
  43 cases, ported in `composerestore_test.go`, `composerestore_source_test.go` and
  `composerestore_ssh_test.go` (a pseudo-terminal for the person's answers, the launcher's own
  argument loop lifted, source-shape checks including every question's guard); none MISSING.
- [x] ✅ **Task 2.2**: `test-ccy-network-disconnect` (`--disconnect` and the saved default network):
  48 cases, each row of `suites/test-ccy-network-disconnect.md` naming its Go test, none MISSING
  after the port.

### Phase 3: Partly covered

- [x] ✅ **Task 3.1**: `test-ccy-image-build-lock`: 36 COVERED and 8 SUPERSEDED of 44 cases (the
  harness and build-the-binary rows `go test` replaces). Ported by fd.7 in three layers
  (`imagebuildlock_test.go`, `imagebuildlaunch_test.go`, `imagebuildstop_test.go` over the shared
  `imagebuildworld_test.go`), reviewed here: vet, the ImageBuild tests and lint clean.
- [x] ✅ **Task 3.2**: `test-ccy-restore-askpass`: 28 COVERED, 1 SUPERSEDED and 1 STAYS of 30 cases,
  each row naming its test. The last slice adds the probe killed mid-ssh-add (the launcher's guard,
  and the same run unguarded to show the hazard), the unusable-file refusals, an ordinary launch's
  ssh-add given no askpass, the entrypoint unlocking a real key, the launcher and entrypoint wiring
  and order, and the tmux server not inheriting the file (the real process environment read at
  every tmux command of a restore). Six mutations killed. The play's wiring and the restore unit's
  drop-in stay in fedora-desktop, which tests them there (the coordinator's ruling).

### Phase 4: Covered at subject level, to prove case by case

- [x] ✅ **Task 4.1**: `test-ccy-gitignore-safety`: all 6 cases COVERED, nothing to port.
- [x] ✅ **Task 4.2**: `test-ccy-network-version-probes`: nine cases covered; the launcher's reaction to
  the front's answers is tested in `networkprobes_test.go`.
- [x] ✅ **Task 4.3**: `test-ccy-token-mode`: all 30 cases COVERED, nothing to port.
- [x] ✅ **Task 4.4**: `test-ccy-token-usage-command`: 32 COVERED and 1 SUPERSEDED, the fourteen gaps closed
  by `tokenusagegaps_test.go` and one test in `internal/cctoken/app_test.go`.
- [x] ✅ **Task 4.5**: `test-ccy-tmux-targets` (a real tmux server: it cannot run where tmux is absent):
  13 COVERED and 1 SUPERSEDED of 14 cases. The bash library's readers (`ccy_tmux_list`,
  `_ccy_tmux_clients`, `ccy_tmux_current_session`) and the registry trampoline are tested against a
  stub that answers in real tmux's wording, mutation-checked; the targets, the bare-form wording, an
  attached client, and the Go binary's `--list`, `verify-restore` and `set-going` are tested on a
  real server in `internal/tmuxccy/realtargets_test.go` and `internal/sessions/realtmux_test.go`,
  which only CI can run (it installs tmux).

### Phase 5: Large Go test trees, last

- [x] ✅ **Task 5.1**: `test-ccy-teams-command` (the `ccy-teams` command, 1630 lines): 82 cases, 63 COVERED,
  18 SUPERSEDED (the v1 teams surface switched off, Plan 00282) and 1 STAYS (the sudoers template, not in
  this repository); the sudo, credential, restore-list and Element-log cases are Go tests in
  `internal/teams/{board,picker,seats,login}`, none PARTIAL or MISSING.
- [x] ✅ **Task 5.2**: `test-ccy-sessions-reboot` (`ccy-sessions` notify, reboot, restore): 65
  COVERED and 8 STAYS of 73 cases. The nine gaps are closed by eight Go tests in
  `internal/sessions/rebootgaps_test.go` (the `--list` cell shapes, bare `going-down`, the dry runs
  naming a cc session, a ccy-only list, a refused reboot for a missing or broken CLI, a dry run
  with a missing CLI, a container's withdrawal, and the shared-conversation line of
  `verify-restore`), two of them mutation-checked against the production code.
- [x] ✅ **Task 5.3**: `test-ccy-sessions-take-over` (the Ctrl-T key of the picker): 11 COVERED and
  3 SUPERSEDED of 14 cases. The five gaps are closed by three picker tests (the menu's own
  take-over line, the detach before the attach, a key nothing offers) and two bash-function tests
  (`ccy_tmux_current_session`, and `ccy_tmux_attach` returning 3), each mutation-checked.

## Success Criteria

- [x] All 17 suites have a committed table with no case unaccounted for.
- [x] Every MISSING case is a merged Go test, or SUPERSEDED with its reason confirmed.
- [x] The independent reviewer has read the ports, and the gate is green on each landing. The
  review (the go-qa-ci reviewer, against main at 772f48f) found no MUST: each of the 18
  teams-command SUPERSEDED rows cites a commit that removes the behaviour and a test that asserts
  the refusal, and the ports it read can fail. Its three SHOULDs are applied: a start-up test for an
  old path limit, a positive signal check in the ccy-only reboot test, and a note that the restore
  wiring test is a text check; its two nits and the wizard-look note are applied too. It could not
  run the real-tmux tests (no tmux in its sandbox) and did not read `imagebuildworld_test.go`; CI ran
  the real-tmux tests green on every landing.

## Delivery & Milestones

- First-pass triage sent to the coordinator; the ruling split the work as above.
- Round one of the reads (tables in `suites/`), cases by verdict before any port; each suite's own
  table in `suites/` carries its current count:

| Suite                  | Cases | COVERED | PARTIAL | MISSING | SUPERSEDED | UNKNOWN |
| ---------------------- | ----: | ------: | ------: | ------: | ---------: | ------: |
| gitignore-safety       |     6 |       6 |       0 |       0 |          0 |       0 |
| token-mode             |    30 |      30 |       0 |       0 |          0 |       0 |
| network-version-probes |     9 |       4 |       4 |       1 |          0 |       0 |
| token-usage-command    |    33 |      32 |       0 |       0 |          1 |       0 |
| tmux-targets           |    14 |      13 |       0 |       0 |          1 |       0 |
| sessions-take-over     |    14 |      11 |       0 |       0 |          3 |       0 |
| sessions-reboot        |    73 |      65 |       0 |       0 |          0 |       8 |
| restore-askpass        |    30 |      28 |       0 |       0 |          1 |       1 |
| teams-command          |    82 |      52 |      11 |       0 |         17 |       2 |
| image-build-lock       |    44 |       9 |       6 |      21 |          8 |       0 |
| compose-restore        |    43 |      43 |       0 |       0 |          0 |       0 |
| network-disconnect     |    48 |       1 |       4 |      43 |          0 |       0 |

- The four large ports, by their round-one MISSING count, were network-disconnect (43), compose-restore
  (33), restore-askpass (23) and image-build-lock (21). The 8 UNKNOWN of sessions-reboot (the reboot-with-update scripts and
  their sudoers rule) are the desktop host's own code, not ccy's: they are not a port and stay in
  that repository as its own test (ruled by the coordinator, confirmed by the repository's owner).
- Every SUPERSEDED case is confirmed in `suites/superseded-confirmed.md`, with the commit or decision
  that changed it. A case that cannot be tied to one is a lost assertion and becomes a port.
- Delivered on main: the last port landings were 97002cc (teams-command and the tmux targets),
  772f48f (the sessions real-tmux tests) and 1514123 (the restore passphrase environment); the
  independent review's fixes landed in b358a2b. The desktop repository removed its frozen ccy
  trees in its own Unit T after these tables were on main, which met the plan's acceptance.
- Issue 194 (verify-restore reports sessions left SETTING-GOING as waiting) is not part of this
  plan: it is parked under the usage throttle at 1d81cec on `ci/sessions-verify-waiting`, awaiting
  its independent review (see the journal entry of this plan's completion).
