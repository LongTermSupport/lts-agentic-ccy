# Plan 00039: qa git asks only a checked top level

**Status**: Complete (596253a61)
**Created**: 2026-12-24
**Owner**: dev
**Priority**: Medium

## Overview

Issue 308. git answers for the work tree it finds from the directory it runs in. In a root that is
not that tree's top level, such as a copy of a commit inside another checkout, it answers for the
outer tree, and a QA gate judges files that are not the root's. The kit's `qakit/gittree` refuses
such a root and is the one place a git command is built.

The sweep found two places that built a git command: `qa-nokill-containerwatch`, and
`bashlimits.OSGit`, which `qa-bash-limits` and `qa-image-version-bump` run git through.

## Goals

- Every git command in the `qa` module is built through `gittree.Open`.
- A rule holds that: `project_qa_git_tree`.

## Non-Goals

- The root module: the issue and the rule are about the QA gates.

## Tasks

### Phase 1: the class

- [x] ✅ **Task 1.1**: red cases for both callers, and the rule red on both
- [x] ✅ **Task 1.2**: open the root with `gittree.Open` in `bashlimits` and `qa-nokill-containerwatch`
- [x] ✅ **Task 1.3**: `qa-image-version-bump` takes `--root`: its stage starts it below the top level

## Success Criteria

- [x] The rule reports nothing over the `qa` module, and the Go gate and CI pass

## Delivery & Milestones

- Delivered to `main` in 596253a61.
- `qa-bash-limits` and `qa-image-version-bump` now refuse a start below the top level with no
  `--root`; the next release note says so.
