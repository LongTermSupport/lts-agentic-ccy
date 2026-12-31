# Plan 00064: lightning commands from the release

**Status**: Not Started
**Created**: 2026-12-31
**Owner**: dev
**Priority**: Medium

## Overview

fedora-desktop builds `agent-bus-lightning` and `teamchat-lightning` from its own copy of their
source. Its copy can go once its plays install the released binaries instead.

ccy has nothing to add for that. `release.yml` builds every command under `cmd/` for amd64 and
arm64, so each release already carries both, lists them in `sha256sums.txt` and names them in
`ccy-manifest.json`. v0.1.119 holds all four assets. fedora-desktop already has the task that
installs one pinned release asset (`tasks/ccy-release-command.yml`).

## Goals

- fedora-desktop installs both commands from a pinned ccy release and holds no copy of their source.

## Non-Goals

- Changing the manifest class of the two commands. They stay `none`: the plays that want them name
  them, and `user-bin` would put them on every host.
- Changing what either command does.
- Moving `desktopenv`, `matrixclients` or `playlock` out of fedora-desktop. Code that stays there
  imports each: `internal/open`, `chat-client-info` and a test in `internal/checkoutguards`.

## Tasks

### Phase 1: ccy

- [ ] ⬜ **Task 1.1**: compare the packages the two commands build on (`internal/bus` and the
  shared packages) with fedora-desktop's copies, and take over any change only its side holds.
  `internal/lightning` is compared, with nothing to take over: the differences are later changes
  made here, and fedora-desktop moving `team-defaults.json` to `vars/` (same content) and
  dropping its test.

### Phase 2: fedora-desktop

- [ ] ⬜ **Task 2.1**: pin the four assets in `ccy-release.pin`, and replace the two
  `build-go-command.yml` imports with `ccy-release-command.yml`, in the two element plays.
- [ ] ⬜ **Task 2.2**: before the switch, check the plays against what the released commands do
  and their copy does not:
  - a team that names no client opens in Lightning on the agent-bus path;
  - a Lightning team that names no diagnostics setting gets the shared default, which is on;
  - a teamchat entry may give `base_url` and `ca_file` where the host has no approved record.
- [ ] ⬜ **Task 2.3**: delete the two commands, `internal/lightning` and `internal/bus`, once
  nothing else there imports them.

## Success Criteria

- [ ] Both element plays run clean with the released binaries, with a team's launcher and watch
  service working.
- [ ] fedora-desktop holds no source for either command.

## Delivery & Milestones
