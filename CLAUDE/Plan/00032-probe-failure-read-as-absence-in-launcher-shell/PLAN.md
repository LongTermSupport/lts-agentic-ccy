# Plan 00032: probe failure read as absence in launcher shell

**Status**: In Progress
**Created**: 2026-12-22
**Owner**: dev
**Priority**: Medium

## Overview

Issue 250. The launcher's shell asks a question of another program and reads the answer from its
exit status, so "could not say" becomes "not there", and ccy then builds, offers, skips or drops
something on that reading. The issue names seven places in `lib/`; the census below sweeps the
whole of ccy's own shell and finds more.

The class: **a probe answered by exit status alone, where a status the probe (or what carries it)
also gives on failure is taken as the negative answer.** The Go instances were closed under issue
243 (`project_exit_folded_to_absence`); this is the shell half.

## Goals

- Every instance in the census says absence only on the answer that means it, and otherwise stops
  or says it could not check.
- A blocking rule fails the shapes of the class that syntax shows.
- Each fix has a test that was red before it.

## Non-Goals

- Porting the launcher. A site moves to Go only where its fix cannot be made in place.
- The hooks daemon's own shell (`.claude/`), which is not ccy's.

## Context & Background

ccy's bash is ported to Go when reworked and never grows (CLAUDE.md, "Tooling is Go"). A fix in
place must therefore add no net lines to its file. A probe that needs more than that moves into a
Go command the shell calls, as `lib/token-usable.bash` calls `_ccy-token-usable`; `internal/engine`
already tells a missing image apart (`ImageExists`).

## Census

Lines are at commit `6a65d1e92`, paths under `files/var/local/claude-yolo/` unless said.

| Id  | Where                                                              | Probe                            | A failure reads as                              |
| --- | ------------------------------------------------------------------ | -------------------------------- | ----------------------------------------------- |
| H2  | `lib/docker-health.bash:59-60`                                     | `! pgrep`                        | zombie container, offered for stop              |
| H3  | `lib/docker-health.bash:369`                                       | `! pgrep`                        | row labelled `orphan?`                          |
| H4  | `lib/network-management.bash:811`                                  | `network inspect`                | no running containers, offers compose           |
| H5  | `lib/network-management.bash:36,44,62`                             | `network ls` piped to `grep -q`  | no such network                                 |
| H6  | `lib/network-management.bash:1141,1147`, its `compose ps -q`       | `compose ps`, `inspect`          | compose not running, offers to start it         |
| H7  | `lib/tmux-session.bash:110`                                        | `list-clients` piped to `wc -l`  | no second client, so it is not detached         |
| H8  | `lib/ssh-handling.bash:58,61,64`, `lib/network-management.bash:55` | `git config --get`, `git remote` | no remote, which picks the key and the network  |
| C1  | `claude-yolo:1989`                                                 | `image inspect`                  | no base image, full uncached rebuild            |
| C2  | `claude-yolo:1994,2005`                                            | `image inspect`                  | no base image, its update is skipped silently   |
| C3  | `claude-yolo:2003`                                                 | `image inspect`                  | no image, the update is skipped                 |
| C4  | `claude-yolo:2095`                                                 | `image inspect`                  | no project image, full rebuild instead          |
| C5  | `claude-yolo:987`                                                  | `image inspect`                  | no image, flags go unvalidated                  |
| C6  | `claude-yolo:2476`                                                 | `network ls` piped to `grep -q`  | the named network does not exist                |
| C7  | `claude-yolo:2600`                                                 | `network ls` piped to `grep -q`  | the saved network is gone, offers compose       |
| C8  | `lib/ssh-handling.bash:110`                                        | `ssh -G`                         | the alias is not a GitHub host                  |
| C9  | `claude-yolo:432`                                                  | `image inspect`                  | no image, the help of Claude Code is not shown  |
| C10 | `claude-yolo:2074`                                                 | `image inspect`                  | no project image, "building for the first time" |
| C11 | `claude-yolo:2191`                                                 | `image inspect`                  | no project image, the base image runs instead   |
| H9  | `lib/common.bash:777,779`                                          | `image inspect`                  | label `0` or `unknown`, so a rebuild            |
| H10 | `lib/ssh-handling.bash:207`                                        | `ssh -G` piped to `awk`          | the host declares no identity file              |
| H11 | `lib/image-build.bash:15`                                          | `image inspect`                  | "first time setup", so a build                  |
| H12 | `lib/image-build.bash:49`                                          | `image inspect`                  | the project image is not current, so a build    |
| C12 | `claude-yolo:2058`                                                 | `image inspect`                  | `unknown`, which reads as "base image updated"  |
| T1  | `files/opt/claude-yolo/optional/child-claude/bin/ccy-claude:98`    | read of `/proc/1/environ`        | PID 1 holds no token (still exits non-zero)     |

Judged and not of the class, and written so the rule passes them:

- `lib/docker-health.bash:121`: a failure is shown as `unknown`; assign that word on failure.
- `claude-yolo:3854`: says it could not list; one line with `||` in place of the `if`.

Judged and not of the class, and not flagged: `lib/docker-health.bash:102,367` (shown as
`unknown`), `claude-yolo:2665` (says the other engine did not list), `claude-yolo:1552`
(`ccy_token_usable` exits on every failure but "no usage left"), `claude-yolo:984` (an unanswered
host `claude --help` falls through to the image's), `claude-yolo:3501` (only a message).

Found by the rule over the whole repository (31 sites, all in `claude-yolo` and `lib/`), by
`git grep` for what it cannot see (H7, T1), and by reading every captured probe (H11, H12, C12).

## Technical Decisions

- **The rule** is ast-grep over bash. It judges named probes in the shapes above; a probe it cannot
  name is not seen, and its page says so. It lands in its own pull request after the fixes, and
  blocks only once the whole tree is clean under it, with no exemption added to make it pass. The
  test that every extensionless shell script is named in the glob list is a separate commit there.
- **The fix, by probe:** `pgrep` and `git config --get`: 1 is the negative answer, any other
  non-zero stops with the message. A listing piped to a match: take the listing first and fail if
  it fails, then match. An image or network inspect: through Go, which tells "no such" apart.

## Tasks

### Phase 1: the rule and the census

- [x] ✅ **Task 1.1**: the ast-grep rule, its cases and page (branch `ci/probe-rule-250`); run it
  and reconcile with the census.
- [x] ✅ **Task 1.2**: the Python rule also fails a handler that calls `sys.exit`; its page records
  the handlers it cannot name (a method, an imported name). Landed in `5942afd2e`.

### Phase 2: fixes, each red first

- [ ] 🔄 **Task 2.1**: image probes (C1 to C5, C9 to C12, H9, H11, H12). Fixed, through the Go
  front's `--image-exists` (C9 instead shows the engine's words: help works with no front). H11 and
  H12 have a behaviour test that was red. The sites in the launcher's own body have the rule as
  their red check and no behaviour test yet.
- [x] ✅ **Task 2.2**: network probes (H4, H5, C6, C7), each with a test that was red. H4 asks `ps`
  filtered by the network: podman 4's `network inspect` has no `.Containers` (read in its source,
  not run), so H4 always read "none" there.
- [x] ✅ **Task 2.3**: `pgrep` probes (H2, H3), test first. Both use one helper and the tighter
  name pattern.
- [x] ✅ **Task 2.4**: git and ssh probes (H8, H10, C8), test first. H8 also covers the
  `git rev-parse` guard before those reads, which the census missed; it is gone. Not covered: a
  repository git refuses for its owner answers `git config` with 1, so it reads as no remote.
- [x] ✅ **Task 2.5**: compose, tmux hook and token probes (H6, H7, T1), test first. The hook (and
  its Go copy) now detaches when it cannot list the terminals, as attaching already refuses. T1's
  test stands a socket in for `/proc/1/environ`: it passes `-r` and cannot be opened.
- [x] ✅ **Task 2.6**: the DNS summary names only the servers added. Another class (a failure
  summarised as success), seen during the sweep.
- [x] ✅ **Task 2.7**: the two sites judged harmless are rewritten, so the rule reports nothing and
  needs no exemption.

## Success Criteria

- [x] The rule is blocking in the gate and reports nothing.
- [ ] Every census row is fixed, with a test that was red. Fixed; the image probes in the
  launcher's own body (C1 to C5, C10 to C12) had the rule as their only red check.
- [x] ccy's bash is no longer in total than before; a shared helper may lengthen its own file.
- [x] A second seat has reviewed the fixes (pull request 253).

## Delivery & Milestones

- Census written.
- Fixes: pull request 253. The rule: its own pull request on top.
