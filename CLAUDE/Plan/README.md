# Plans Index

Structured plan-based development tracking. Each plan lives in a numbered
folder (e.g. `00001-feature-name/`) with a `PLAN.md` file.

## Plan Numbering

- Plans use 5-digit zero-padded sequential numbers: `00001-`, `00002-`, etc.
- Use kebab-case for folder names: `00001-add-authentication/`

## Active Plans

- [00001: ccy extraction](00001-ccy-extraction/PLAN.md) - In Progress: scaffolding done, waits on fedora-desktop Plan 00270 Phase 1 and the kit and teamchat releases

- [00009: ci runner path](00009-ci-runner-path/PLAN.md) - In Progress: the non-interactive ccy path for CI jobs, in the Go front (issue 138)

- [00011: session tooling defect reports](00011-session-tooling-defect-reports/PLAN.md) - In Progress: `ccy-defect-report` builds a redacted issue body for a defect in the ccy or team tooling (issue 145); the command ships in 0.1.21, the skill waits on the owner

- [00012: seat token ranges and automatic failover](00012-seat-token-ranges-and-automatic-failover/PLAN.md) - In Progress: ccy runs the token failover by itself and an empty range waits for a reset and tells the team (issue 176)

- [00013: port remaining bash tests](00013-port-remaining-bash-tests/PLAN.md) - In Progress: the fedora-desktop bash tests that exercise ccy are ported to Go here before that repository deletes its copies; Plan 00015 covered or ported the 17 suites, the open boxes still need ticking against it

- [00014: not normal screen detector](00014-not-normal-screen-detector/PLAN.md) - In Progress: flag any session whose screen is not a known normal one, to its coordinator, for container and host sessions (issue 188)

- [00016: restart dev vm](00016-restart-dev-vm/PLAN.md) - In Progress: one unattended command winds down and compacts every session, reboots, restores, verifies and prints a per-session table (issue 206)

- [00018: liaison seat read only](00018-liaison-seat-read-only/PLAN.md) - In Progress: a teamchat liaison seat's checkout is mounted read-only and the seat holds no write credential, with a proof (issue 203)

- [00025: host cc seat restore token](00025-host-cc-seat-restore-token/PLAN.md) - In Progress: a host cc seat started at the token chooser records the chosen token's name, so the boot restore starts it with no person (issue 225)

- [00027: dead pane of a failed start](00027-dead-pane-of-a-failed-start/PLAN.md) - In Progress: restore treats a session holding only a failed start's dead pane as not running, closes it and starts the session; the list reads it as not started (issue 102)

- [00028: seat managed settings rollout](00028-seat-managed-settings-rollout/PLAN.md) - In Progress: running seats get the managed settings by a resume into a current container, never a copy, and the file keeps mode 0444 (issue 217)

- [00029: seat standby and job seats](00029-seat-standby-and-job-seats/PLAN.md) - In Progress: a standby seat is compacted and shut down to be resumed; a job seat takes one job, runs /clear and exits, never resumed

- [00030: session retoken and restore token fallback](00030-session-retoken-and-restore-token-fallback/PLAN.md) - In Progress: one `ccy-sessions` verb moves a session to another pool token (and model) in one safe step, and restore starts a session on a token with usage left when its recorded one is used up

- [00031: seat viewer and estate rollout](00031-seat-viewer-and-estate-rollout/PLAN.md) - In Progress: a design brief for a read-only view of every seat, one route to restart and upgrade seats, what ccy lacks, and the stack options

- [00033: seat usage snapshot](00033-seat-usage-snapshot/PLAN.md) - In Progress: the host writes each seat's token usage windows to a file the seat reads read-only (issue 182)

- [00035: no update or commit at start](00035-no-update-or-commit-at-start/PLAN.md) - In Progress: a start never updates Claude Code, and a host names the version (issue 272)

- [00037: v1 take down without the play](00037-v1-take-down-without-the-play/PLAN.md) - In Progress: a declared agent-bus team is taken down by the installed installer, with nothing edited when the means is missing (issue 299)

- [00056: bash launcher port to go](00056-bash-launcher-port-to-go/PLAN.md) - Not Started: the launcher and libraries are ported to Go, leaves first and the launcher last

- [00057: temporary files created exclusively](00057-temporary-files-created-exclusively/PLAN.md) - Not Started: a blocking rule that every temporary file is created exclusively

- [00059: seat lifecycle control](00059-seat-lifecycle-control/PLAN.md) - Not Started: start, exit, restart, freeze and thaw chosen from the menus (issues 100 and 140)

- [00060: reader seat launch](00060-reader-seat-launch/PLAN.md) - In Progress: a seat that reads untrusted text is locked down by the launcher: no credential, read-only checkout, closed network (issue 374)

- [00061: mail room seat launch](00061-mail-room-seat-launch/PLAN.md) - Not Started: the seat that reads mail has teamchat's one notice tool and no other, restricted by the launcher too (issue 381)

- [00062: release copy drift](00062-release-copy-drift/PLAN.md) - Not Started: a copy of a release file has one source or a check that fails when it differs from its release (issue 384)

- [00064: lightning commands from the release](00064-lightning-commands-from-the-release/PLAN.md) - Not Started: the two Lightning commands are installed from a ccy release, so the desktop repository can drop its copy

## Completed Plans

- [00058: stopped session leftovers](Completed/00058-stopped-session-leftovers/PLAN.md) - Complete: a stopped session holds nothing back and a record said to be kept stays, delivered in b11b64a01

- [00054: stop closes a session with no turn](Completed/00054-stop-closes-a-session-with-no-turn/PLAN.md) - Complete: a session that has had no turn is closed without a compaction, the two wind-downs the same, delivered in f8bd1b35d

- [00053: restore refusal names one working command](Completed/00053-restore-refusal-names-one-working-command/PLAN.md) - Complete: the restore's refusal over a conversation record names one command that is accepted in that state, delivered in e74c2f940

- [00036: one command surface](Completed/00036-one-command-surface/PLAN.md) - Complete: a reviewed design for one command surface, not built, with the restore dry run help and the teamchat restart of a `cc` session corrected (issue 280), delivered in da2a5b328, b815d5170 and 541ca81f3

- [00045: failed command read as an answer](Completed/00045-failed-command-read-as-an-answer/PLAN.md) - Complete: a run that gave no answer of its own is reported as itself, held by the kit's exit status rule, delivered in ccde125fd and 050b547cf

- [00049: team wind down compacts at once](Completed/00049-team-wind-down-compacts-at-once/PLAN.md) - Complete: `ccy-teams wind-down` compacts each session as soon as it has answered (issue 171), delivered in 1d32856de and 29756d3d2; its usage text takes the summary from the command, released as v0.1.116

- [00048: seat role on session cards](Completed/00048-seat-role-on-session-cards/PLAN.md) - Complete: a seat line shows the team's current duty, says where another answer comes from and why none is known (issues 103 and 112), delivered in 915c90673

- [00052: parity fakes exit at once under race](Completed/00052-parity-fakes-exit-at-once-under-race/PLAN.md) - Complete: the launcher parity tests' time in a race build (issue 369), delivered in f0d58ce785

- [00051: set-going build wait per session](Completed/00051-set-going-build-wait-per-session/PLAN.md) - Complete: each pending session has its own wait, and the build wording is held by a test (issue 224), delivered in 89b6b3f28 and released as v0.1.102

- [00050: restored seat checks its agent keys](Completed/00050-restored-seat-checks-its-agent-keys/PLAN.md) - Complete: a restored host seat's SSH agent is asked for its keys (issue 226), delivered in 75e6bd779 and released as v0.1.101

- [00047: retire dead bash functions](Completed/00047-retire-dead-bash-functions/PLAN.md) - Complete: every bash function has a caller outside tests, held by a check, delivered in b39539831 (v0.1.92) and 78bd25569

- [00046: build steps stop on a failed download](Completed/00046-build-steps-stop-on-a-failed-download/PLAN.md) - Complete: every download in a Dockerfile step or documented example stops the build when it fails, held by a check, delivered in 02e3dad0a and released as v0.1.91

- [00040: ccylaunch tests run in parallel](Completed/00040-ccylaunch-tests-run-in-parallel/PLAN.md) - Complete: the launcher tests that share nothing run at the same time, held by a rule (issue 315), delivered in b26d0eb23

- [00032: probe failure read as absence in launcher shell](Completed/00032-probe-failure-read-as-absence-in-launcher-shell/PLAN.md) - Complete: a shell probe that fails no longer reads as "not there", held by a blocking rule and behaviour tests (issue 250), delivered in bc20536c5

- [00044: delegated lock contract](Completed/00044-delegated-lock-contract/PLAN.md) - Complete: a delegated play lock lasts until the last process holding it ends, stated on `Delegate` and pinned by a test (issue 324), delivered in f017dc2a5

- [00043: a process gone is either answer](Completed/00043-a-process-gone-is-either-answer/PLAN.md) - Complete: every per-process read takes both "file not found" and "no such process" as the process being gone (issue 326), delivered in d1cac2acc and released as v0.1.88

- [00042: a released lock is unlocked](Completed/00042-a-released-lock-is-unlocked/PLAN.md) - Complete: every lock the Go code takes is let go by unlocking it, held by a rule, delivered in 531e9e6fe and released as v0.1.87

- [00041: clear callers git variables](Completed/00041-clear-callers-git-variables/PLAN.md) - Complete: the launcher and entrypoint clear inherited repository variables before asking git (issue 318), delivered in 30afac9de and released as v0.1.86

- [00026: seat nickname display](Completed/00026-seat-nickname-display/PLAN.md) - Complete: ccy shows a seat's short nickname next to its id in ccy-sessions and tmux titles (issue 219), delivered in 37dabe3f5 and 09a6b8eb9, released as v0.1.80

- [00039: qa git asks only a checked top level](Completed/00039-qa-git-asks-only-a-checked-top-level/PLAN.md) - Complete: the QA gates build a git command only for a root git confirms is a top level, held by a rule (issue 308), delivered in 596253a61

- [00038: move qa packages to kit v090](Completed/00038-move-qa-packages-to-kit-v090/PLAN.md) - Complete: the `qa` module's four copies of the kit's QA plumbing are replaced by `qakit/` at v0.13.0, delivered in ac26325ee

- [00034: unattended container scan in Go](Completed/00034-unattended-container-scan-in-go/PLAN.md) - Complete: the orphaned-container scan reads every spelling of a container's client, in Go (issue 233), delivered in 03db20e68 by PR 259

- [00023: ccy boot units](Completed/00023-ccy-boot-units/PLAN.md) - Complete: `ccy-sessions boot-units enable|disable|status` writes the restore, set-going and post-boot user units and enables them without starting any, so ccy owns their text and ordering, with a blocking rule that keeps their names in one package; delivered in f03907a01 and released as v0.1.49 (installing repository's issue 627)

- [00022: release links every required value](Completed/00022-release-links-every-required-value/PLAN.md) - Complete: a value a command takes only from a link flag is linked by the release build, so the released `ccc` carries the image version it needs; delivered in 05586e099 and released as v0.1.48 (issue 214)

- [00021: stat error is not absence](Completed/00021-stat-error-is-not-absence/PLAN.md) - Complete: a Stat or Lstat error is never read as "the file is not there"; the blocking rule `project_stat_error_is_absence` and its five fixes, delivered in f0a995f and released as v0.1.47 (issue 212)

- [00019: ssh extra aliases](Completed/00019-ssh-extra-aliases/PLAN.md) - Complete: `--ssh-alias` adds a GitHub deploy key for another repository to a launch, with its own key and stanza and a new host command `_ccy-ssh-alias`, delivered in 54a7a15 and released as v0.1.46 (issue 207)

- [00020: ccc git confinement](Completed/00020-ccc-git-confinement/PLAN.md) - Complete: a `ccc` session binds the folder's `.git` read-only and a `.git` that is a link or file is refused, with real-git proof that planted hooks, programs, worktrees and gitfiles are inert, delivered in 2ee5814 and released as v0.1.45 (issue 213)

- [00017: ccy container cache cap](Completed/00017-ccy-container-cache-cap/PLAN.md) - Complete: a long-lived session's package caches are pruned back under one limit, by a small command in the image, delivered in d87529e and released as v0.1.43 (issue 208)

- [00015: fedora-desktop suites covered or ported](Completed/00015-fedora-desktop-suites-covered-or-ported/PLAN.md) - Complete: each of the 17 fedora-desktop test suites ends COVERED by a named ccy test or PORTED to Go before the cut-over, delivered in 97002cc, 772f48f, 1514123 and b358a2b

- [00005: gosec file modes](Completed/00005-gosec-file-modes/PLAN.md) - Complete: G302 and G306 leave the gosec exclusions through `rootfs.Chmod`, the end of issue 151, delivered in d16b4db

- [00006: Code Mode on every restore](Completed/00006-code-mode-restore/PLAN.md) - Complete: `--code-mode` is replayed by a restore and handed to the container, delivered in v0.1.8 (5dc010e)

Older completed plans are listed in [Completed/README.md](Completed/README.md).

## Cancelled Plans

- [00010: ccy project image rebuilds cheap](Cancelled/00010-ccy-project-image-rebuilds-cheap/PLAN.md) - Cancelled: scaffolded and never filled in; it reached the repository by mistake

- [00055: reader job runner design](Cancelled/00055-reader-job-runner-design/PLAN.md) - Cancelled: the reader runs as a ccy seat with a locked-down configuration, so the runner is not built (issue 374)

## Statistics

- **Total**: 62
- **Active**: 24
- **Completed**: 36
- **Cancelled**: 2
