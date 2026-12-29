# Plan 00035: no update or commit at start

**Status**: In Progress
**Created**: 2026-12-23
**Owner**: dev
**Priority**: High

## Overview

Issue 272. A start can run a container, install the newest Claude Code into the image and commit
it, while somebody waits and at a large cost in disk writes. Upgrades are to be made by
infrastructure code, never by a start, and a host must be able to name the version.

## Findings (read from the launcher on `main`, nothing run)

- `auto_update_claude_code` runs at launch, once a day per image: it reads the image's version by
  running it, and when behind calls `update_claude_inplace` (run, `npm install -g ...@latest`,
  commit). `CCY_AUTO_UPDATE=0` makes it a notice.
- A session that asks to restart calls `update_claude_inplace` whatever that variable says.
- `--rebuild=claude` and `--rebuild=project` call the same function, by hand.
- The Dockerfile installs Claude Code with no version.
- In-container auto-update is off (`DISABLE_AUTOUPDATER` in `managed-settings.json`), so the
  in-start update is today what keeps sessions current.
- Today's managed route: none. Images are rebuilt by a start or by a person running
  `ccy --rebuild`.

## Design

1. **One install route: the image build.** The managed command, `--rebuild=claude` and a first
   start run the build with the version as a build argument. `update_claude_inplace` and the
   commit go.
2. **The version is exact before the build.** `latest` is resolved against the registry first and
   passed as that version, so the build cache cannot keep an old layer. An unreachable registry
   fails the command by name, with no fallback. The image label records what `claude --version`
   says inside the build.
3. **One host configuration file names the version** (exact, or `latest`, the default; anything
   else stops). The build, the managed command and `--rebuild` read it. Not an environment
   variable: a shell, a schedule and systemd would differ. The file and its owner are named in
   Task 2.1.
4. **A managed command** brings the base image and the existing project images to that version and
   starts no session. Project images carry a label naming the project and the base version so
   they can be found. This repository ships the command; the host's infrastructure code schedules
   it.
5. **A start never updates.** The daily check, its stamp cache, the restart-path update and
   `CCY_AUTO_UPDATE` go. A start that still finds that variable set says once that it is unused.
6. **A stopped schedule shows.** An image label holds the install time; a start reads the label
   only (no container, no network) and warns when it is older than 14 days.

A start still builds where it must: no image, a changed ccy image version, a changed project
Dockerfile, or a project image whose base moved without the managed command.

## Order

The setting and the managed command land before the start update is removed, or in one release.
The host schedule is another repository's change and must be in place before that repository pins
the release that removes the start update.

## Goals

- A start and a restart run no update container and commit no image.
- A host names the Claude Code version, and every install route installs exactly that.
- A documented managed route keeps hosts current.

## Non-Goals

- Host `cc` sessions (issue 247).
- The ownership scan at start (`workspace_relabel_preflight`): read, reported, and planned on its
  own after this one.

## Tasks

### Phase 1: review

- [x] ✅ **Task 1.1**: independent review of this design (notes, none blocking; taken in above).

### Phase 2: the version and the managed route

- [ ] 🔄 **Task 2.1**: the configuration file, validation, build argument and labels, tests first.
  Done: `~/.config/claude-yolo/claude-code-version`, its validation and `latest` resolution
  (`internal/claudeversion`), printed by `container-images claude-version`; the image build passes
  it as `CLAUDE_CODE_VERSION`. The gate's `command-class` reads that install line (a whole
  version as a variable after a literal package name). The image is labelled
  `claude-code-version` with the version the build asked for (the launcher always asks for an
  exact one; a build by hand is labelled `latest`), not with a second read inside the build.
  Limit: the label is checked in the build file, not in a built image.
  Left: the install-time label. ⛔ To settle first: a label that changes on every build gives the
  base image a new ID on every managed run, which rebuilds project images; a label kept in a
  cached layer keeps an old time while the schedule runs.
- [ ] ⬜ **Task 2.2**: the managed command, including project images; `--rebuild=claude` uses the
  build; documentation.

### Phase 3: no update at start

- [ ] ⬜ **Task 3.1**: red tests: a launch on an image behind the registry, and a restart, make no
  engine `run` for an update and no `commit`; a start with no image still builds.
- [ ] ⬜ **Task 3.2**: remove the start and restart update; add the age warning and the unused
  variable notice.
- [ ] ⬜ **Task 3.3**: every text in images, help and docs that tells a session to restart for a
  newer Claude Code says what is now true.

## Success Criteria

- [ ] The tests of Task 3.1 fail before the change and pass after it.
- [ ] With a version set, a fresh build and the managed command end on exactly it.
- [ ] With nothing set, a build installs the latest.

## Delivery & Milestones

- Issue 272 filed.
- Design reviewed.
