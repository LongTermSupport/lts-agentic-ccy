# Plan 00035: no update or commit at start

**Status**: Not Started
**Created**: 2026-12-23
**Owner**: dev
**Priority**: High

## Overview

Issue 272. A start can run a container, install the newest Claude Code into the image and commit
it, while somebody waits and at a large cost in disk writes. Upgrades are to be made by
infrastructure code, never by a start, and a host must be able to name the version.

No code is built until an independent reviewer has read this plan.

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

1. **A start never updates.** Remove `auto_update_claude_code` and its stamp cache, and the update
   on the restart path. No version probe at start either: it runs a container.
2. **One host setting, the version**: default `latest`; anything else must be an exact version or
   the command stops. The build takes it as a build argument, `update_claude_inplace` installs it,
   and the image is labelled with the version installed. `CCY_AUTO_UPDATE` is removed.
3. **One managed command** brings the base image to the named version and exits without starting a
   session. Infrastructure code runs it on a schedule; this repository ships the command and
   documents the line, and the host's own tooling owns the schedule.
4. `--rebuild=...` stays as the by-hand route.

A start still **builds** where it must: no image yet, a changed ccy image version, a changed
project Dockerfile, or a project image whose base moved. After a managed update each project's
next start therefore rebuilds its image.

## Open questions for the review

- Is that project rebuild at start acceptable, or must the managed command rebuild project images
  too? It cannot list checkouts that have never started on the host.
- Where the version setting lives: an environment variable, or ccy's host configuration.
- Each in-place commit adds a layer. Should the managed command do a full build instead?
- How a host notices its schedule stopped: the label and a warning at start that reads only the
  label (no container)?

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

- [ ] ⬜ **Task 1.1**: independent review of this design; answer the open questions.

### Phase 2: no update at start

- [ ] ⬜ **Task 2.1**: red test: a launch on an image behind the registry, and a restart, make no
  engine `run` for an update and no `commit`.
- [ ] ⬜ **Task 2.2**: remove the start and restart update; update help, docs and changelog.

### Phase 3: the version and the managed route

- [ ] ⬜ **Task 3.1**: version setting, validation, build argument and image label, tests first.
- [ ] ⬜ **Task 3.2**: the managed command and its documentation.

## Success Criteria

- [ ] The tests of Task 2.1 fail before the change and pass after it.
- [ ] With a version set, a fresh build and the managed command end on exactly it.
- [ ] With nothing set, a build installs the latest.

## Delivery & Milestones

- Issue 272 filed.
