# Plan 00005: gosec file modes

**Status**: Complete
**Created**: 2026-12-09
**Owner**: dev
**Priority**: Medium

## Overview

Issue 151 asked that the gosec exclusions imported with the gate shrink to what is justified.
G301, G304 and G703 were fixed earlier (a55e3b6, a40d757). G302 and G306 were still excluded for
the whole tree on the ground that a fixture must be executable or a test reads its mode back.
Un-excluding them found 14 sites: one in production (the checkout pin makes its store
directories searchable) and 13 in tests. All 14 call `os.Chmod` or `os.WriteFile` with a literal
mode over 0600.

## Goals

- G302 and G306 leave `.golangci.yml`; the exclusions left are G204 (process seams) and the
  checksum rules G401, G501 and G505, each with its reason.

## Non-Goals

- Lowering any mode: each site's mode is what its consumer needs (a searchable directory, an
  executable fixture, a mode a test reads back).

## Decisions

- One helper, `rootfs.Chmod`, takes the mode as an argument and changes the mode through an
  `os.Root` rooted at the path's directory, like `rootfs.WriteFile` and `rootfs.OpenFile`. The 14
  sites use it, so a mode over 0600 is stated at the call and no site is exempted.
- A link at the path is refused rather than followed: a test proves a link out of the directory
  never changes its target's mode.

## Tasks

### Phase 1: the class

- [x] ✅ **Task 1.1**: `rootfs.Chmod` with tests (a file, a directory, a link out, a missing path).
- [x] ✅ **Task 1.2**: The 14 sites use `rootfs.Chmod` or `rootfs.WriteFile`; G302 and G306 leave
  `.golangci.yml`.

## Success Criteria

- [x] golangci passes with only G204, G401, G501 and G505 excluded.
- [x] CI is green on the delivery commit.

## Delivery & Milestones

- Delivered in d16b4db: `rootfs.Chmod`, the 14 sites, and G302 and G306 out of `.golangci.yml`.
  No release: tests, a helper and linter configuration only.
