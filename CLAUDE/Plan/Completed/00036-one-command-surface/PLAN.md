# Plan 00036: one command surface

**Status**: Complete (delivered in da2a5b328, b815d5170 and 541ca81f3)
**Created**: 2026-12-23
**Owner**: dev
**Priority**: Medium

## Overview

`ccy`, `ccy-sessions` and `ccy-teams` overlap, `restore --dry-run` prints a wall of text, and it is
not clear how to start or restart the seats of a team (issue #280). This plan designs one command
surface with output a person can act on.

## Goals

- One verb per case: start a seat, restart a stopped one, restore after a reboot, switch token,
  see what runs.
- Human output of one line per seat, running or stopped, with the one safe next command.

## Non-Goals

- No build before the design has been reviewed by someone who did not write it.

## Tasks

### Phase 1: design

- [x] ✅ **Task 1.1**: draft the design in `design.md`, the bare `--teams` record defect included.
  Its statements about today's commands are corrected against the code.
- [x] ✅ **Task 1.2**: independent review of the draft; take or answer each finding. The review
  taken in `2dc3ae5dd` has no recorded author; a fresh one, of `92bd3377a` and `b85e5afaf`, by a
  reader who did not write the draft, had its findings taken. It read the help texts and a few
  lines of code, not behaviour, and sections 2 and 6 are proposals. The corrections of
  `b85e5afaf` had no tool check when the review passed them; the later one found the dry run's
  stdout described wrongly, corrected before the design reached `main`.
- [x] ✅ **Task 1.3**: settle with a test whether `ccy-teams restart` on a teamchat team closes a
  running `cc` session; fix it, red first, if it does. It did: it closed one and started it again.
  It now leaves it running and says how to resume it: the recommended default of the design, not
  a human decision. Limits: all on the package's fakes, with no real session. That shutdown's
  finding hands over a `cc` session is shown by the session's name; the restart decides by the
  record's prefix, and closes nothing that has no record. That the seat is resumable with
  `ccy-teams seats recent` after `/exit` rests on the help text, not on a run.
- [x] ✅ **Task 1.4**: the help of `ccy-sessions restore --dry-run` names every line it prints on
  stdout, the seat pass's `would start` and `would not start` included, red first. The test
  `TestRestoreHelpNamesEveryLineADryRunPrintsOnStdout` runs a dry run that prints all three kinds
  and requires the help to name each kind printed; a kind no run of its fixture prints is not
  covered.

## Success Criteria

- [x] A reviewed design with a recommended default for each open question. Limits: the review read
  help texts and a few lines of code, not behaviour (task 1.2); the defaults are recommendations,
  not human decisions; the surface itself is not built and needs a plan of its own.

## Delivery & Milestones

- Issue #280 opened with this plan.
