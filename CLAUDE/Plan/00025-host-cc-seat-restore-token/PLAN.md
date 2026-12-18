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
- An agent cannot make that record say what the person did not choose: the chooser is not
  drivable from inside ccy's tmux.
- A seat that cannot be restarted says why, once per boot.

## Non-Goals

- Any change to the chooser's menu, or to how ccy (container) seats take a token.
- A fingerprint of the token: a pool file renewed under the same name must keep working.
- Seats with no recorded token name: they stay declined as today.

## Tasks

### Phase 1: the chooser is not drivable by an agent (before the record write)

- [ ] ⬜ **Task 1.1**: Read how `cc` decides where it may run (`ccy_tmux_insulate`, the exit 78
  paths) and state which launches can reach the chooser from inside ccy's tmux. Test first.
- [ ] ⬜ **Task 1.2**: Refuse the chooser from inside ccy's tmux (exit 78, one message naming the
  terminal to start at). A launch with `--token NAME` still starts, since it asks nothing.

### Phase 2: the record names the chosen token

- [ ] ⬜ **Task 2.1**: After `select_token` succeeds, `cc` writes the chosen NAME into the seat's
  record: derived from the chosen file's name, never its content, and not for the Desktop entry
  (that seat stays without a token and stays declined). Written in Go, not in bash.
- [ ] ⬜ **Task 2.2**: Canary test: a pool file holding a known sentinel and the `oat` prefix;
  after a launch neither appears in any record, log or process argument.

### Phase 3: the restore starts a host seat from its record

- [ ] ⬜ **Task 3.1**: The seat pass starts a host seat whose record has the cc launcher and a
  `--token` word, and keeps declining one without (a ccy seat with a `--token` word is not read
  as a host seat). Test both, and that the replay of a record without `--token` cannot reach the
  chooser (cc then needs a terminal and fails, which is right).
- [ ] ⬜ **Task 3.2**: A token that is refused (missing, expired, shadowed) is reported in the
  seat's restore result as `not started: token NAME <refusal>`, counted as needing a person, once
  per boot with no retry loop. The shadow warning of a name that two pool files share is written
  into the same line, not left on a stderr nobody reads.

## Success Criteria

- [ ] A host seat started at the chooser is restored by the boot restore with no person.
- [ ] Nothing but the person's own chooser choice can put a token name into a host seat's record
  through cc.
- [ ] No token value or prefix is found in any record, log or argument (canary test).
- [ ] A seat whose token no longer resolves is reported with the refusal, once.

## Delivery & Milestones

<!-- Curated milestones + delivery commit hashes only. -->

- Design reviewed read-only on issue 225; conditions carried into Phases 1 to 3.
