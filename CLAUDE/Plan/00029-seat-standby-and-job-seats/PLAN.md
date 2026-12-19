# Plan 00029: seat standby and job seats

**Status**: Not Started
**Created**: 2026-12-19
**Owner**: dev
**Priority**: Medium

## Overview

A seat today lives until it is stopped, and a stopped seat is resumed with its conversation. The owner
wants two lifecycles on top of that (Q163). A **standby** seat is compacted, shut down cleanly and
resumable later: the machinery for it already exists (`sessclose` compacts, waits, then `/exit`s;
a restore resumes by the recorded conversation id), so this mode is mostly a named, requestable
state. A **job seat** is started fresh, given one job, and when it is done it runs `/clear` and exits
cleanly, and is never resumed: nothing of the job is left in its context. The first user is the
untrusted-data proxy of teamchat Plan 00024 (the email reader), where a resumed thread would carry
untrusted text from one job into the next.

The plan covers how a job is handed in and its result handed back, how a coordinator starts one, the
limits on a job seat's tools and hooks configuration, and what teamchat must add. The teamchat parts
are agreed with that project before anything is built; go-qa-ci reviews the plan.

## Goals

- A coordinator can ask a seat to go on standby, and later bring it back with its conversation.
- A coordinator can start a job seat with one job, receive its result, and find the seat gone and
  its record retired, with `/clear` having run before the exit.
- A job seat is never resumed: a restore, a restart and a team start all skip its record.
- A job seat's tools and hooks are the narrowest its job needs, set by ccy at start and not
  loosenable from inside the session.

## Non-Goals

- Building the email reader itself (teamchat Plan 00024).
- Changing how an ordinary seat is started, resumed or wound down.
- A scheduler: the coordinator decides when a job starts.

## Open design points (settled with teamchat and go-qa-ci before the tasks below are built)

1. **Hand-in.** Proposed: the coordinator sends the job over the team bus as a message of a new
   kind naming the job's id, its instruction and its inputs; ccy starts the seat with that as its
   first prompt. teamchat must carry the kind and refuse a second job to the same seat.
2. **Hand-back.** Proposed: the seat answers once with a closed verb carrying the job id and a
   result file path, then its job is over; ccy waits for that answer, runs `/clear`, then `/exit`.
   A seat that exits without answering is a failed job, reported to the coordinator, never retried
   silently.
3. **Start.** Proposed: a ccy subcommand a coordinator's host seat runs, taking the job file, the
   directory and the tool profile, and printing the job id. It records the seat as a job so no
   restore picks it up.
4. **Tool and hook limits.** Proposed: a named profile per kind of job, written into the managed
   settings of the job's container (Plan 00028's route), denying every tool the job does not name;
   the hooks daemon's seat guards stay on.
5. **What teamchat adds.** The job message kind, the single-answer rule, a job-seat membership
   that is not a standing roster entry, and an exit signal the coordinator can wait on.

## Tasks

### Phase 1: Agree

- [ ] ⬜ **Task 1.1**: Settle the five open points with the teamchat project and record the agreed wording here.
- [ ] ⬜ **Task 1.2**: go-qa-ci review of the agreed plan.

### Phase 2: Standby

- [ ] ⬜ **Task 2.1**: Name the standby state in the sessions record, reached through `sessclose`, and shown in `ccy-sessions`.

### Phase 3: Job seats

- [ ] ⬜ **Task 3.1**: The start subcommand and the job record that restore skips.
- [ ] ⬜ **Task 3.2**: The `/clear`-then-exit close, tested through the tmux fakes.
- [ ] ⬜ **Task 3.3**: The tool profile for the first job kind.

## Success Criteria

- [ ] A job seat started, answered and closed leaves no running session and no resumable record.
- [ ] A test fails if a restore, restart or team start would resume a job record.
- [ ] A seat put on standby and brought back resumes its conversation.

## Delivery & Milestones

- Not delivered.
