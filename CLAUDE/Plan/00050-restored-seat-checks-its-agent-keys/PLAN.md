# Plan 00050: restored seat checks its agent keys

**Status**: In Progress
**Created**: 2026-12-27
**Owner**: dev
**Priority**: Medium

## Overview

Issue 226: a restored host seat started with no SSH agent. Release 0.1.60 does the first half: a
restore and `ccy-teams restart` find the agent socket (`tmuxccy.AgentSocket`) and launch a `cc` seat
with it, and a restore says when there is none. What is left is the second half the issue asks for,
a check that the seat can list agent keys: the socket is looked for and never asked, so a socket
nothing listens on is carried as found, and an agent that holds no key is not mentioned.

The class is a resource handed to a seat because it was found, never asked whether it works. No
detector can express it, so it is fixed conventionally.

## Goals

- A socket nothing listens on is passed over for the next place an agent is looked for.
- A restore and a restart of a host seat ask the agent for its keys (`ssh-add -l`) and say when it
  holds none or does not answer. The seat still starts.
- Nothing the agent lists is printed.

## Non-Goals

- Refusing to start a seat with no agent or no key: a host whose keys are plain default files
  restores today. The issue's owner may overrule; this is the default already stated on the issue.
- A `ccy` session, which takes an agent only with `--ssh-agent`.
- A run on a real boot, which needs a host with the boot unit.

## Places

| Place                            | Change                                   |
| -------------------------------- | ---------------------------------------- |
| `internal/tmuxccy/agentsock.go`  | pass over a socket that does not connect |
| `internal/tmuxccy/`              | ask the agent for its keys, in one place |
| `internal/sessions/agentsock.go` | say what the check found                 |
| `internal/teams/restart/jobs.go` | say what the check found                 |

## Tasks

### Phase 1: tests first

- [ ] ⬜ **Task 1.1**: a socket nothing listens on is passed over (`internal/tmuxccy`)
- [ ] ⬜ **Task 1.2**: a restored host seat whose agent holds no key, or does not answer, starts and
  is said so; one whose agent holds keys is not, and no line of the listing is printed
  (`internal/sessions`)
- [ ] ⬜ **Task 1.3**: a restarted host seat likewise (`internal/teams/restart`)

### Phase 2: fix

- [ ] ⬜ **Task 2.1**: the places above, a changelog entry and the version step
- [ ] ⬜ **Task 2.2**: readers by sha, the gate, the landing

## Success Criteria

- [ ] The tests of phase 1 fail before the fix and pass after it.

## Delivery & Milestones

- Tests of phase 1: dd1373588. Their run over the old code and over the fix is not made yet.
