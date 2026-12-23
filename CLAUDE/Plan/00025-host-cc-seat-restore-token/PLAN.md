# Plan 00025: host cc seat restore token

**Status**: In Progress
**Created**: 2026-12-18
**Owner**: dev
**Priority**: High

## Overview

A host `cc` seat started by hand through the token chooser leaves a restore record with no token
name, so the boot restore declines it and it stays down until a person comes (issue 225). The
rest of the route exists: `cc --token NAME` starts with no chooser, a record that keeps
`--token NAME` restores with no prompt, and `ccy-sessions declare --name cc-NAME` makes a cc
record. What is missing is where a hand-started seat gets its token name.

The design is on issue 225 (comment of 2026-12-18) and was reviewed read-only against the code,
with conditions that this plan carries. Only a token's NAME is ever recorded, never its value.
The restore replays a name a record holds and never picks one. A name that no longer resolves
fails that seat with the fix, never a prompt and never another token.

## Goals

- A host seat started at the chooser records the chosen token's name, so the boot restore
  starts it from its record with no person.
- Through cc, an agent cannot make that record say what the person did not choose: the chooser
  is refused to a command in a pane that is not the pane's launcher. The verbs
  (`ccy-sessions record-token`, `cc-token record`) are open to anything that can run them, at the
  trust of `declare`; keystrokes sent to a pane already at the chooser are not detectable.
- A seat that cannot be restarted says why, once per boot.

## Non-Goals

- Any change to the chooser's menu, or to how ccy (container) seats take a token.
- A fingerprint of the token: a pool file renewed under the same name must keep working.
- Seats with no recorded token name: they stay declined as today.

## Tasks

### Phase 1: the chooser is not drivable by an agent (before the record write)

- [x] ✅ **Task 1.1**: Read how `cc` decides where it may run. Finding: the chooser always runs
  in a pane of ccy's tmux (the insulation re-executes cc there first), so the line is not "inside
  ccy's tmux" but "the pane's own launcher" (`ccy_tmux_current_session` names the session only
  then). An agent's command in a pane gets none. Typing into a pane that is already at the
  chooser (send-keys) is not detectable and is said so in the changelog.

- [x] ✅ **Task 1.2**: `cc` refuses the chooser to a command in a pane of ccy's tmux that is not
  the pane's launcher (exit 78, naming the way out). `--token NAME` still starts. Held by a text
  test, since cc needs a terminal.

- [ ] ⬜ **Task 1.3**: A real-tmux test that a command started as `bash -c cc` in a pane is
  refused at the chooser, and a pane's own launcher is not (the helper accepts the pane's first
  process or its parent). It needs a host with tmux; this sandbox has none, and a test that cannot
  be run here could turn CI red unseen. Open.

### Phase 2: the record names the chosen token

- [x] ✅ **Task 2.1**: After the chooser, `cc` runs `cc-token record SESSION FILE`, which hands the
  file's NAME (never its content; the Desktop entry has no file and records nothing) to
  `ccy-sessions record-token`. A failed record stops the start.
- [x] ✅ **Task 2.2**: Canary test (`TestRecordHandsOverTheFilesNameNeverItsValue`): a pool file
  holding a sentinel; it and the prefix appear in no command, environment, output or record. A
  value given where a name belongs is refused without being repeated, in `tokens.ValidName`,
  `cc-token`, and the registry's refusal.

### Phase 3: the restore starts a host seat from its record

- [x] ✅ **Task 3.1**: A record the boot restore reads (cc launcher, `--token NAME`) is already
  started by the record-based restore; the seat pass declines only a seat that has no record.
  `TestARecordRecordTokenWroteIsJudgedByTheRestoreCheck` shows a record `record-token` wrote is
  RESTORABLE, and UNRESTORABLE token-missing once the token leaves the pool. A replay of a record
  with no `--token` reaches the chooser only through cc's own terminal requirement (it fails with
  no terminal, which is right); the restore does not refuse such a record.
- [x] ✅ **Task 3.2**: A token that is gone, expired, used up or unreadable is reported by the
  restore as UNRESTORABLE with the fix, counted in the end-of-run line, once per boot with no retry
  loop; already so for cc records (`TestRestoreCheckJudgesTheRecordsTokenAsTheLaunchWould`, which
  now holds the missing and expired cc cases). The shadow warning of a name that two pool files
  share is in the restore's own note for the record
  (`TestRestoreCheckSaysWhichFilesOfARecordedTokenAreNeverRead`), as well as on `cc-token file`'s
  stderr at the seat's start.

## Success Criteria

- [ ] A host seat started at the chooser is restored by the boot restore with no person.
- [ ] Nothing but the person's own chooser choice can put a token name into a host seat's record
  through cc.
- [ ] No token value or prefix is found in any record, log or argument (canary test).
- [ ] A seat whose token no longer resolves is reported with the refusal, once.

## Delivery & Milestones

<!-- Curated milestones + delivery commit hashes only. -->

- Design reviewed read-only on issue 225; conditions carried into Phases 1 to 3.
