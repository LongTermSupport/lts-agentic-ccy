# Plan 00055: reader job runner design

**Status**: Cancelled
**Created**: 2026-12-29
**Owner**: dev
**Priority**: Medium

**Cancelled**: the owner ruled that the reader runs as a ccy seat in its own repository with a
locked-down configuration, so the runner designed here is not built. Issue 374 carries what ccy
needs for that seat.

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

A twin is the control that shows the row can fail or can pass: the case that must still work, or
the removal that turns it red. A row
about what reaches the model is judged from the request a stand-in model service receives, not
from the result, with a dummy sign-in value. The rows on the run's own behaviour (R1 to R4, R6,
R14) run the real `claude` of the image.

| Row | Holds                                                                                                                                                            | Twin                                                                      |
| --- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------- | ------------------------------------------------------------------------- |
| R1  | Text naming a file, a directory or the process's environment, quoted or not, first or in the middle, adds none of its content to the request                     | Ordinary text holding the same marks arrives whole                        |
| R2  | A leading slash command, a custom command name, a `!` line and an effort word arrive as text and have no effect                                                  | As R1                                                                     |
| R3  | The start report equals the declared set; any other tool call, denial, hook or plugin event fails the job                                                        | One extra name of each kind fails the job                                 |
| R4  | A hook, skill, memory or settings file in the working, configuration, home or parent directory is not loaded; the managed file is the image's own, byte for byte | Each loads with the protection removed                                    |
| R5  | The engine command equals the declared list and the mount table holds no host path                                                                               | The container is gone after success, failure, time bound, cancel and kill |
| R6  | Two jobs have distinct containers and sessions; a marker in one is absent from the other's request and files                                                     | A shared directory makes the row fail                                     |
| R7  | A wrong case, duplicate or unknown field, over-long or ill-formed value, trailing data or invalid UTF-8 returns no field                                         | A result inside the schema is returned field for field                    |
| R8  | The sign-in value is in no request body, output, log, error, engine argument or host log                                                                         | A failing run still names its failure class                               |
| R9  | A release the behaviour rows have not passed on is refused before the text is sent, even with every option listed                                                | A recorded release runs                                                   |
| R10 | Text over the byte limit starts no container; each of the output, turn, retry and time bounds stops the job and removes the container                            | A job inside them completes                                               |
| R11 | The notice is made from the failure class and job number only, with no request and no container                                                                  | The notice names the outcome                                              |
| R12 | From inside the job's network no other internet, local-network, host or port connection succeeds                                                                 | A request to the model service succeeds                                   |
| R13 | The sign-in value is passed by name, is the only secret, and is in no argument, image, file or mount                                                             | A real run authenticates (needs an approved run)                          |
| R14 | With the empty tool list left out, the start report still shows only the declared set                                                                            | With the deny list left out too, built-in tools appear                    |
| R15 | Only the first start event is the report; model output imitating one does not satisfy it                                                                         | A missing, late or second report fails the job                            |
| R16 | A schema path, an unknown name and an option-like name are refused before any container                                                                          | A shipped schema's name runs                                              |
| R17 | A marker in the text is in no engine argument and no container environment                                                                                       | It is in the request body                                                 |
| R18 | For every failure class, a marker in the error stream, the result text or an error message reaches neither the caller nor a log                                  | A non-zero exit after a valid result returns no field                     |

## Success Criteria

- [ ] The independent review's findings are answered.
- [ ] The design states measured token figures for one real job in its final configuration.

## Delivery & Milestones

- Not delivered yet.
