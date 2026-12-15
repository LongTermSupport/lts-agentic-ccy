# Plan 00012: seat token ranges and automatic failover

**Status**: Blocked
**Blocked on**: criterion 1 waits for the operations hold to lift and for a host that declares the
failover (a laptop keeps it off until the owner wants it); criterion 2 waits for the play change
filed in the fedora-desktop repository (#627), taken by its own seat. Everything ccy owns is done.
**Created**: 2026-12-11
**Owner**: dev
**Priority**: High

## Overview

The owner's requirement (issue 176): every seat has a range of Claude account tokens and moves
freely between them as needed, automatically. Today `ccy-session-token-failover` (issue 149) moves a
`ccy-` session at its limit to the next token of a hand-written list, but nothing in ccy runs it,
an empty list only exits 1, and the range belongs to a session name, not to a seat.

This plan delivers the first slice, in the order the owner's operations lead set: the failover runs
by itself inside ccy (issue 176 gap 2), and a seat with no token left waits for the earliest reset
and tells the team (gap 5). The seat-owned range (gap 1) and the other gaps are a second slice.

Every task is test first: the test is written and seen red before the code that turns it green.
Defence Before Fix, the coverage floor of 90 and the full gate in a fresh clone apply to each.

## Goals

- ccy installs, enables and reports its own user units for the failover: one owner holds the file.
- A host with a token list runs the failover once a minute with no other repository's help.
- A seat whose whole list is used up is not retried every minute: it waits for the earliest reset
  and moves then.
- The team's coordinator is told once per episode, naming the session and the tokens by name.

## Non-Goals

- The seat-owned range, host `cc` seats, an in-place switch, spreading seats across the pool
  (issue 176 gaps 1, 3, 4 and 6): slice 2.
- Reading, printing or recording any token value, anywhere.
- Installing on a real host: that is a deploy and waits for the operations hold.

## Tasks

### Phase 1: the failover runs by itself inside ccy

- [x] ✅ **Task 1.1**: The text of `ccy-token-failover.service` (oneshot `ccy-session-token-failover`)
  and `.timer` (once a minute), with a condition on the token lists file so a host with none starts
  nothing. A package beside `internal/teams/seatsweep/units.go`.
  - Acceptance: golden tests of both texts; the condition names the lists file.
- [x] ✅ **Task 1.2**: `ccy-sessions failover enable|disable|status`. Enable writes the two user
  units, reloads and enables the timer through the systemd adapter; every step idempotent, a second
  enable changes nothing; status says whether the units are installed and what systemd answers of
  the timer. The engine writes no "last ran" record, so a last-ran line is an engine change and
  belongs to Task 2.1, where the engine is reworked.
  - Acceptance: tests with fakes for enable twice, disable, a failing `systemctl` (loud, no partial
    write left claiming success), and status for an installed and a not-installed host.
- [x] ✅ **Task 1.3**: A launch that has a token list ensures the timer is enabled: one line, silent
  when it already is, never fatal to the launch. The launch that starts sessions on a host is
  `ccy-sessions restore`, so the ensure runs at the start of a real restore (not `--check`, not
  `--dry-run`), and nothing in the bash launcher changes.
  - Acceptance: a launch test with a fake that records the ensure call once; a launch with no list
    makes none.

### Phase 2: an empty range waits for a reset and says so

- [x] ✅ **Task 2.1**: The engine, with no token of a session's list under the limit, works out the
  earliest reset from the exhaustion times it already keeps (`state.go`, `noteExhausted`), records
  "waiting until T" for the session, does not try again before T and moves the session at T.
  - Acceptance: tests with a fake clock: all tokens used up records the wait and exits as today;
    a run before T does nothing; a run after T moves.
- [x] ✅ **Task 2.2**: One teamchat message to the team's coordinator per episode, naming the session,
  the tokens by name and the reset time, never a value; a state mark keeps a second run from
  repeating it, and a new episode (a move happened between) sends again.
  - Acceptance: tests with a fake channel for one message across several runs, and a second after a
    move; a test that no token value is in the message.

### Phase 3: documentation and the cross-repo follow-up

- [x] ✅ **Task 3.1**: `docs/ccy.md` and the changelog say that ccy owns the units, how to enable
  them and what a wait looks like.
- [x] ✅ **Task 3.2**: Cross-repo follow-up, filed by the coordinator in fedora-desktop: its play stops
  writing its own copy of any ccy unit and calls `ccy-sessions failover enable` instead. Installing
  on a real host waits for the operations hold. Filed as fedora-desktop#627.

## Success Criteria

- [ ] On a host with a token list and the timer enabled, a seat whose token is used up moves
  with no action by anyone, and a seat with nothing left waits and its coordinator hears once.
- [ ] No other repository writes a ccy unit.
- [x] ✅ The full gate is green and the coverage of every changed package is at least 90.

## Delivery & Milestones

- Plan approved by the coordinator; units owned by ccy, the alert a teamchat message to the
  coordinator, the seat-owned range a second slice.
