# Plan 00014: not normal screen detector

**Status**: In Progress
**Created**: 2026-12-14
**Owner**: dev
**Priority**: High

## Overview

A session can sit at a Claude Code screen that is not the normal idle or working screen (an Ask
dialog, a permission prompt, a limit screen, a menu) and say nothing to anyone until a person
happens to look. ccy names such screens one at a time (`screen.KnownPrompts` and friends), so every
new Claude Code screen is a new miss. This plan inverts it: recognise the normal screens, and flag
everything else after a hold time, to the seat's coordinator, for container sessions and host
sessions alike. The case, the shape and the acceptance are in lts-agentic-ccy#188.

The classifier is one Go package function used by the live detector and by `restore.Judge` (#21), so
"normal" has one definition. The detector is a pure episode machine (samples in, raise or clear or
nothing out) behind fakes for the screen source, the clock and the bus, so it is unit tested without
tmux or teamchat.

## Goals

- A screen is Normal only when it matches an allow-listed signature; every other screen, including
  one nobody has seen, is Abnormal by default.
- An abnormal screen held for 3 samples over at least 60 s raises one scrubbed message to the seat's
  coordinator; a return to normal clears it; reminders and a per-coordinator ceiling bound the volume.
- The usage-limit screen is its own class: an undeliverable message to a seat on it sends a notice
  naming the seat and the reset time, hands to the token failover with its wait, and never relaunches.
- A failed-delivery signal from teamchat triggers one immediate read of that seat's screen.
- `restore.Judge` consults the same classifier, so an unknown screen is no longer read as fine.

## Non-Goals

- No relaunch, no key sent to a stuck session, no shortening of the failover wait.
- No change to teamchat itself (its half is its own issue, linked from #188).
- No new bash: all of it is Go.

## Tasks

### Phase 1: Classifier

- [ ] ⬜ **Task 1.1**: A failing test per known abnormal golden (Ask dialog, permission prompt,
  conversation picker, trust screen, limit screen) and per normal golden (ready, busy, typed).
- [ ] ⬜ **Task 1.2**: `screen.Classify(pane) Class` (Normal, Abnormal, UsageLimit) with Abnormal as
  the default; a rule or test that a new `screen.State` value must be classified.
- [ ] ⬜ **Task 1.3**: Usage-limit screen parse: the reset time when shown, an explicit unknown when not.

### Phase 2: Scrub and episode machine

- [ ] ⬜ **Task 2.1**: `Scrub(excerpt)`: last 12 non-blank lines, tokens, key material, credentialed
  URLs and environment values masked; a pane it cannot scrub yields the class name only. One test per pattern.
- [ ] ⬜ **Task 2.2**: Pure episode machine: 3 samples over 60 s, one raise per episode, reminders at
  15 min then hourly (max 4), a clear on recovery, a per-coordinator hourly ceiling folding surplus
  into one digest; seats waiting on a human marked and raised once.

### Phase 3: Raise and read

- [ ] ⬜ **Task 3.1**: Bus raise through the existing teamchat path (`WARN <seat>: not on a normal screen for <T>` plus key: value lines), tested with a fake bus.
- [ ] ⬜ **Task 3.2**: Readers: the supervisor pty source for container sessions and wrapped host
  sessions; the registry-driven tmux `capture-pane` poll for the rest.
- [ ] ⬜ **Task 3.3**: Limit-screen notice and failover hand-off; failed-delivery signal consumer
  (one immediate read, no window wait).

### Phase 4: Wire in and release

- [ ] ⬜ **Task 4.1**: `restore.Judge` consults `Classify` (closes #21).
- [ ] ⬜ **Task 4.2**: Docs and changelog; launcher and container version bump together if image
  paths change; the local gate green.
- [ ] ⬜ **Task 4.3**: Independent review of the branch, findings fixed on the topic, then the signed
  landing merge, CI green, main moved.

## Success Criteria

- [ ] Every acceptance item in #188 passes in a test; the end-to-end open-a-dialog check is run on
  a container session and on a host session once the release is deployed.
- [ ] An unknown screen is Abnormal, proven by a test.
- [ ] The full gate is green and coverage holds at or above the repository's floor.

## Delivery & Milestones

- Issue: lts-agentic-ccy#188. Extraction requests from the extraction seats come before this work.
