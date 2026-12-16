# Plan 00017: ccy container cache cap

**Status**: Complete (delivered in d87529e, released as v0.1.43)
**Created**: 2026-12-16
**Owner**: dev
**Priority**: Medium

## Overview

A ccy session container keeps its package caches (npm, pip, and composer where a project adds
it) in the container's writable layer, which lives in the engine's storage on the host. They are
deleted when the container exits and grow for as long as a session runs, so a long-lived seat
can hold gigabytes of cache (issue 208: a 2.7 GB case). Nothing caps them.

This plan builds candidate A of the design on issue 208: a small Go command shipped in the image
that sums the cache directories, prunes with each tool's own command only when the total is over
one limit, reports loudly and retries on failure, and never stops the session. The entrypoint
starts it at launch and on a timer. The sharing options (a read-only shared layer, a proxy) are
left for a later plan, if the shared footprint still matters after the cap.

## Goals

- One limit (default 1 GiB, overridable per launch, a whole number, never unlimited) for the
  combined size of the npm, pip and composer caches in a container.
- The cap holds for a long-lived session: checked at start and on a timer, pruned only above the
  limit, with each tool's own prune command.
- A failed prune or a size still over the limit is reported in the container's log and retried;
  a tool that is not installed is skipped by design and is not an error.
- Go code, unit tested through fakes, gated by go-qa; the image and launcher versions bump
  together.

## Non-Goals

- A shared cache between containers (read-only layer, proxy): rejected for now on issue 208.
- A storage quota or a tmpfs per cache: both fail the session's own writes or move the cost to
  memory (issue 208).
- Pruning anything but the three package caches.

## Tasks

### Phase 1: Measure

- [x] ✅ **Task 1.1**: Take the measurements issue 208 lists, on a real long-lived seat: the size
  split between the npm, pip and composer caches (taken: npm only, the others absent), and whether
  each tool's own prune command succeeds while the cache is in use (npm taken, on a throwaway
  cache with a second npm running: exit 0; pip and composer are not installed on that seat and
  stay unmeasured, which the command's skip of an absent tool and its retry cover).

### Phase 2: The command

- [x] ✅ **Task 2.1**: A package that sums the cache directories and prunes above the limit
  through a fake-able runner, test-first: over the limit prunes each present tool, under the
  limit does nothing, an absent tool is skipped, a failing prune is reported and retried, and the
  limit setting is validated.
- [x] ✅ **Task 2.2**: The command in `cmd/` that runs it once and on a timer, and exits with a
  clear message on a bad setting.

### Phase 3: Wire and ship

- [x] ✅ **Task 3.1**: The image carries the command; the entrypoint starts it; the launcher passes
  the limit setting; docs and changelog; image and launcher versions bump together.
- [x] ✅ **Task 3.2**: Release, and report the numbers on issue 208.

## Success Criteria

- [x] A session whose caches pass the limit has them pruned back under it without stopping
  (proved by the package's tests through a fake runner, and npm's own prune on a throwaway cache).
- [x] A bad limit setting is refused at launch with a message naming the setting.
- [x] The Go gate passes and CI is green on the landing merge.

## Delivery & Milestones

- Not yet delivered.
