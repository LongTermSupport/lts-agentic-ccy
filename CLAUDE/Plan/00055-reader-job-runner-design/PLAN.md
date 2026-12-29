# Plan 00055: reader job runner design

**Status**: In Progress
**Created**: 2026-12-29
**Owner**: dev
**Priority**: Medium

## Overview

Issue 374: run a job on untrusted text in a new context and return only a structured result to
the caller. This plan is the design and its acceptance rows, nothing built. The design is
[DESIGN.md](DESIGN.md). It gets its own independent security review, by a fresh session that did
not write it.

## Goals

- A design whose every promise has an acceptance row.
- The token use of one real job in the final configuration, measured and stated.

## Non-Goals

- Code, a running reader or a credential. None is started or used by this plan until approved.
- What any caller does with a result, beyond treating it as data.

## Tasks

### Phase 1: the design

- [x] ✅ **Task 1.1**: write the design and its acceptance rows.
- [ ] ⬜ **Task 1.2**: independent security review; every finding answered in the design.

### Phase 2: measurements, once a run is approved

- [ ] ⬜ **Task 2.1**: measure what each option does in the image's release, and what
  `claude -p` does with a file reference or a command in standard input.
- [ ] ⬜ **Task 2.2**: measure the token use of one real job and write it in the design.

## Acceptance rows

Each row is a test of the runner, red first. A row with a twin proves the refusal and the case
that must still work.

| Row | Holds                                                                           | Twin                                               |
| --- | ------------------------------------------------------------------------------- | -------------------------------------------------- |
| R1  | Text naming a file adds none of that file's content to the run or the result    | Ordinary text holding the same marks is read whole |
| R2  | Text naming a command runs no command                                           | As R1                                              |
| R3  | The run reports no tool, server, command, skill or plugin                       | A run reporting one fails the job                  |
| R4  | A hook, skill, memory or settings file put where a run looks is not loaded      | The run still answers                              |
| R5  | The working and configuration directories start empty; no host mount            | The container is gone after success and failure    |
| R6  | Each job is a new session and nothing is saved                                  | Two jobs share nothing                             |
| R7  | A result outside the schema or its bounds returns no field                      | A result inside them is returned field for field   |
| R8  | The sign-in value is in no result, log or error                                 | A failing run still names its failure class        |
| R9  | A release lacking an option the design needs is refused before the text is sent | A release with all of them runs                    |
| R10 | A job past its time or token bound is stopped and fails                         | A job inside them completes                        |
| R11 | A notice about a job is written with no model                                   | The notice names the outcome                       |

## Success Criteria

- [ ] The independent review's findings are answered.
- [ ] The design states measured token figures for one real job in its final configuration.

## Delivery & Milestones

- Not delivered yet.
