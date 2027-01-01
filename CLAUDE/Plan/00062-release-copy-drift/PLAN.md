# Plan 00062: release copy drift

**Status**: In Progress
**Created**: 2026-12-31
**Owner**: dev
**Priority**: Medium

## Overview

Files taken from a ccy release and copied elsewhere are not compared with the release afterwards
(issue 384). This plan gives every such copy one of two answers: it goes away, so the release is the
single source, or a check fails when it differs from the release it claims to be.

## Goals

- Every path by which a release file is copied is listed, with its answer.
- One command compares an install, or a kept copy, with a signed release.
- The image's version and its launch check cover every input the image is built from.
- A running session whose image differs from the installed build inputs is reported.

## Non-Goals

- Updating copies inside LXC containers (issue 60 owns that; this plan gives it the check).
- Changing how a release is signed.
- Editing other repositories: they use the check or drop their copy.

## The copies

| Copy                                         | Answer                                      |
| -------------------------------------------- | ------------------------------------------- |
| Build inputs to image                        | content hash, version bump gate (Phase 3)   |
| Image of a session already running           | reported (Task 3.3)                         |
| Image files copied into the session state    | replaced from the image at start (Task 3.4) |
| Host install made from a release             | verify command (Phase 2)                    |
| Install inside an LXC container              | verify command, run by issue 60's owner     |
| Files or commands kept in other repositories | removed, or verify command (Phase 4)        |

## Design

**One source first.** A copy with no reason to exist is removed: whatever needs a release file takes
it from the release at the pinned version. A check is for copies that have to exist.

**What a release says about itself.** Commands are release assets of their own, and the signed
`sha256sums.txt` already digests each one. The files inside the release tarball are not listed there,
so the manifest (`internal/releasemanifest`) gains, for each of them, its SHA-256 and where it is
installed: a class and a name, or `none`. The manifest is itself covered by `sha256sums.txt`.

**The verify verb.** It takes the release's `sha256sums.txt`, its signature, the signers file and the
manifest, verifies the signature and the manifest's digest first, and refuses on either. It then
takes one directory per install class and compares:

- commands, under their installed names, with the asset's digest for the given architecture;
- files, with the manifest's digest;
- a missing entry fails unless the manifest marks it optional; class `none` is not looked for;
- an extra file fails in a directory the release owns whole, and is ignored in a shared one.

It needs no network. The signers file is one the caller already holds, never one taken from the copy
being checked.

**The image.** The content set is every input the build takes: the Dockerfile, every file it copies
from the build context, and the Go it builds. The version bump gate (`qa/imagebump`) derives that set
from the Dockerfile in place of a written list. The launch compares a hash of the same context
inputs, held in an image label, so an image is rebuilt when any of them differs. The label describes
the files in the image, so a later step that changes something else keeps it.

**Running sessions.** The Go the image builds is fetched at a pinned commit, so it is not among the
context inputs; the container version is what stands for it. The session list therefore compares two
labels of each session's image with the installed release, the content hash and
`claude-yolo-version`, and marks a difference in either. It reports and never restarts anything.

**Session state.** What the entrypoint copies from the image into the state directory is made to
match the image, including the removal of an item an earlier image put there. Items the user put
there are left alone. The copying moves from the entrypoint into `ccy-start-claude`, which records
in the state directory each file it installed with its digest: at each start it writes what this
image ships and removes a recorded, unchanged file that this image does not ship. Every other file
is the user's and is never removed, so a stale file installed before the first record stays.

**Detectors.** For the image the class is "a build input outside the content set", held by the gate
that derives the set. For installs and kept copies only a comparison of content can see it, which is
the verb.

## Tasks

### Phase 1: the inventory is confirmed

- [x] ✅ **Task 1.1**: [copies.md](copies.md) lists each copy path with the source `file:line`
  that makes the copy, what keeps that copy current, and which directories the release owns whole.

### Phase 2: the drift check

- [x] ✅ **Task 2.1**: the manifest carries digest and install place for each packed file; a test
  fails when a packed file has no row.
- [x] ✅ **Task 2.2**: the verify verb, test first: a bad signature, an altered file, an altered
  command, a missing file and an extra file in an owned directory each fail; a faithful install
  passes.

### Phase 3: the image

- [x] ✅ **Task 3.1**: the gate derives the content set from the Dockerfile; shown failing when a
  copied file changes without a version bump.
- [x] ✅ **Task 3.2**: the launch hash covers the context inputs; test first.
- [ ] ⬜ **Task 3.3**: the session list marks a differing image; tested with an old, a current, an
  unlabelled and a relabelled image, and one that differs only in its Go.
- [x] ✅ **Task 3.4**: the state directory follows the image; tested with an item removed between two
  images and a user's own item beside it.

### Phase 4: consumers

- [ ] ⬜ **Task 4.1**: the documentation says how to take a file from a release or verify a kept one,
  and a test runs the documented command against a built release tree.

## Success Criteria

- [ ] The verify verb fails on a deliberately altered copy of a real release and passes on a faithful
  one.
- [ ] Every row of the table has a single source or a check.

## Delivery & Milestones

- Not yet delivered.
