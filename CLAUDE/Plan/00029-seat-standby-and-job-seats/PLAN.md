# Plan 00029: seat standby and job seats

**Status**: Not Started
**Created**: 2026-12-19
**Owner**: dev
**Priority**: Medium

**Depends on**: Plan 00028 (a job seat's settings reach its container only when the container is made).

## Overview

A seat today lives until it is stopped, and a stopped seat is resumed with its conversation. The owner
wants two lifecycles on top of that. A **standby** seat is compacted, shut down cleanly and
resumable later: the machinery exists (`sessclose` compacts, waits, then `/exit`s; a restore
resumes by the recorded conversation id), so this mode is a named, requestable state. A **job seat**
is started fresh, given one job, and when it is done it is cleared, exited and its container
removed; it is never resumed. The first user is the untrusted-data proxy of teamchat Plan 00024
(the email reader), where a resumed thread would carry untrusted text from one job into the next.

The plan covers how a job is handed in and its result handed back, how a coordinator starts one, the
isolation, tool and hook limits of a job seat, and what teamchat must add. The teamchat parts are
agreed with that project before anything is built; go-qa-ci reviews the plan.

## Goals

- A coordinator can ask a seat to go on standby, and later bring it back with its conversation.
- A coordinator can start a job seat with one job and receive its result; the seat is then gone,
  its Claude state is not persistent, and its record is retired.
- A job seat is never resumed: a restore, a restart, a boot and a team start all skip it.
- A job seat sees only what its job names: tools, network, credentials, directories and bus identity.

## Non-Goals

- Building the email reader itself (teamchat Plan 00024).
- Changing how an ordinary seat is started, resumed or wound down.
- Host seats as job seats: a job seat is a container seat only, since its guarantee is a removed container.
- A scheduler: the coordinator decides when a job starts.

## Design

### Standby

- A coordinator's host seat requests it by a ccy subcommand naming the seat; it calls `sessclose`.
- Compaction has a deadline. On a hang or failure the seat is left running and reported to the
  coordinator, never killed half-compacted.
- A standby seat is **not** resumed at boot: its record carries the state, and a boot restore skips
  it. Only an explicit wake resumes it, by its recorded conversation id.

### Job seats

1. **Hand-in.** The coordinator sends the job over the team bus as a message of a new kind naming
   the job id, instruction and inputs; ccy starts the seat with it as the first prompt. teamchat
   carries the kind and refuses a second job to the same seat. Agreed with teamchat before build.
2. **Hand-back.** The seat answers once with a closed verb carrying the job id and a result file
   path; ccy waits for it, then ends the seat (point 7). A seat that exits without answering, or
   passes its deadline, is a failed job, reported to the coordinator and never retried silently.
3. **Start.** A ccy subcommand a coordinator's host seat runs, taking the job file, the inputs
   directory and the job kind, printing the job id. **The job record is written before the seat
   starts**, so a crash between the two cannot leave a resumable seat. Restore skips job records.
4. **Tool profile.** An allowlist of the tools the job names (the mechanism is checked against what
   Claude Code offers, a tools flag or setting, and settled before build), with a managed deny as
   the second layer, and a test that a tool not named is absent. It is a **separate file** from the
   shipped managed settings, which keep their no-allow-rule test (Plan 00028). It is in place when
   the container is made: root-owned, 0444, built in or mounted read-only, and it passes the same
   uid 0 and 0444 check.
5. **Isolation.** For a job seat the plan states: network (none, or only what the job names),
   credentials and tokens present (none beyond the bus identity), directories (inputs read-only,
   one writable result directory, nothing else), and bus identity (may answer once and nothing
   else). Each that cannot be decided yet is listed as an open point below.
6. **Untrusted input and settings.** The inputs are files outside any directory the session loads
   settings, instructions or hooks from; project settings and project hooks are off for a job seat;
   the hooks daemon's guards stay on.
7. **End.** `/clear` empties the context but the transcript stays on disk and can be resumed by id,
   so it is not the removal. The guarantee is that the job's Claude state is not persistent: the
   container is removed at exit and no state directory is mounted. ccy waits for `/clear` to take
   effect (the pane returns to its empty prompt) before `/exit`, and that wait is tested.
8. **Failure.** Every job has a deadline and a reaper: a seat that never answers or exits, or a
   host reboot mid-job, ends as a reported failed job. After a reboot the boot restore skips the
   job record, reports the job as failed to the coordinator and retires it, so the skip is never
   silent. The coordinator's host seat retires the record otherwise.
9. **What teamchat adds.** The job message kind, the single-answer rule, a job-seat membership
   that is not a standing roster entry, and an exit signal a coordinator can wait on.

### Agreed with teamchat (their answer, not yet built)

- **Hand-in (1).** A new protocol kind, not a config change: a content key, a verdict kind whose
  authority line reads direction from the coordinator for this one job, the member-side render
  and a golden-corpus case. The job id is unique per team and never reused. One live job per seat
  is checked by the sender's engine and again by the receiving seat's judge. Inputs are paths
  only, never content; the instruction is the coordinator's own text.
- **Hand-back (2).** A closed verb whose only fields are the job id and a result path, checked to
  sit under the job's writable result directory; a second answer for a job id is refused at the
  sender and dropped at the reader. A failed job is not a verb the seat sends: the host side posts
  it as a notice, so a compromised seat can neither fake nor suppress it. The result path is
  checked against the closed schema by teamchat before the coordinator reads it.
- **Membership (9).** Decided by the team's coordinator as an engineering trade-off: shape A
  first, B as a later phase. Shape A: one or a few standing job accounts declared once, each
  running one job at a time, the seat's token not outliving its container. Declaring the accounts
  is the owner's roster step when this is built, put to them then as a step. Shape B: an account
  minted per job by the admin side, stronger and a larger build. To reverse: replace the
  standing accounts with minted ones behind the same start subcommand, which only asks the
  bus side for an identity. A job seat has no standing membership in any room: it posts its one answer and reads only
  its own job message. The exit signal is ccy's own host-side record, with the bus answer as the
  success path only.

### Open points

- Who posts the job message when the coordinator holds no shell: a coordinator verb in its skill,
  limited to one live job per seat. Teamchat's Plan 00024 Task 1.3 waits on the job runner.

- Network policy for the email reader's job kind: none, or one named host.

- Whether the tools flag or setting exists in the installed Claude Code, or the profile must be
  the deny layer alone with a closed built-in list.

- Whether Claude Code can switch project settings and project hooks off for one seat (point 6),
  for instance by a managed-settings switch; if not, the inputs rule alone carries it.

## Tasks

### Phase 1: Agree

- [ ] ⬜ **Task 1.1**: Settle design points 1, 2 and 9 with the teamchat project and the two open points; record the wording here.
- [ ] ⬜ **Task 1.2**: go-qa-ci review of the agreed plan.

### Phase 2: Standby

- [ ] ⬜ **Task 2.1**: The standby state in the sessions record, the request subcommand with its deadline, and the boot restore skipping it; shown in `ccy-sessions`.

### Phase 3: Job seats

- [ ] ⬜ **Task 3.1**: The start subcommand, with the record written first, and restore skipping job records.
- [ ] ⬜ **Task 3.2**: The end: wait for `/clear` to take effect, `/exit`, container removed, tested through the tmux fakes.
- [ ] ⬜ **Task 3.3**: The deadline and reaper for a job that never answers.
- [ ] ⬜ **Task 3.4**: The tool profile file and the isolation for the first job kind.

## Success Criteria

- [ ] A job seat started, answered and ended leaves no running session, no resumable record and no persistent Claude state.
- [ ] A test fails if a restore, restart, boot or team start would resume a job record.
- [ ] A seat on standby is not resumed at boot, and is resumed with its conversation when woken.
- [ ] A job that never answers ends as a reported failed job.
- [ ] A tool the job kind does not name is absent in the job seat.

## Delivery & Milestones

- Not delivered.
