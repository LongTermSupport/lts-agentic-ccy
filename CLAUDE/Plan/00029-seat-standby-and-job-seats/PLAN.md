# Plan 00029: seat standby and job seats

**Status**: In Progress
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
4. **Tool profile.** The documentation shows the allowlist of built-in tools as a launch flag
   (`--tools`) and an SDK option (`tools`), and no settings-file key for it (the whole settings
   reference was read). So the allowlist is the `--tools` flag ccy sets when it starts the seat,
   which the seat cannot change from inside, with a managed deny as the second layer, and a test
   that a tool not named is absent. The deny layer is a **separate file** from the shipped managed
   settings, which keep their no-allow-rule test (Plan 00028). It is in place when the container
   is made: root-owned, 0444, built in or mounted read-only, and it passes the same uid 0 and 0444
   check. A lost flag would mean no allowlist and nothing else would say so, so the start checks that
   `--tools` is in the launched command line and refuses to start the seat when it is missing, with
   a test. Whether an interactive seat honours `--tools` is still Task 1.3; whether a bus message
   reaches an SDK-driven session at all is open and unrun, so nothing here claims it, and the choice
   between the SDK and the CLI stays open until that run.
5. **Isolation.** For a job seat the plan states: network (none, or only what the job names),
   credentials and tokens present (none beyond the bus identity), directories (inputs read-only,
   one writable result directory, nothing else), and bus identity (may answer once and nothing
   else). Each that cannot be decided yet is listed as an open point below.
6. **Untrusted input and settings.** The inputs are files outside any directory the session loads
   settings, instructions or hooks from; project settings and project hooks are off for a job seat.
   The daemon's guards must not depend on project settings, which are off: the job's managed
   settings file registers the daemon's hooks and sets `allowManagedHooksOnly`, so a project hook
   in the job directory cannot load and the guards do. Task 1.3 checks exactly that, and a test
   shows a project hook in the job directory does not run while a daemon guard does.
7. **End.** `/clear` empties the context but the transcript stays on disk and can be resumed by id,
   so it is not the removal. The guarantee is that the job's Claude state is not persistent: the
   container is removed at exit and no state directory is mounted. ccy waits for `/clear` to take
   effect (the pane returns to its empty prompt) before `/exit`, and that wait is tested.
8. **Failure.** Every job has a deadline and a reaper: a seat that never answers or exits, or a
   host reboot mid-job, ends as a reported failed job. After a reboot the boot restore skips the
   job record, reports the job as failed to the coordinator and retires it, so the skip is never
   silent. The coordinator's host seat retires the record otherwise. The reaper also revokes or
   rotates the job account's token, not only retires the record, since a crash, a kill or a reboot
   leaves a standing account's token live; a job account is not reused until that is done, and a
   test kills a job container to show it.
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

## Prior art

Surveyed against Claude Code 2.1.353; the table, its sources and what each row was checked
against are in [PRIOR-ART.md](PRIOR-ART.md). Reading across: every piece of a profile has a
Claude Code mechanism, and none ties them together into a validated, per-job unit with isolation
and a hand-in. That gap is what the starter fills.

## Job profile and starter

A **job profile** is a JSON document, checked against a JSON Schema kept in the repository:

- `name`, `description`, `version`;
- `tools`: the built-in tool allowlist (`--tools`), plus `disallowedTools`;
- `systemPrompt`: text appended to the default prompt;
- `mcpServers`: the servers the job may use, with strict mode on so no other loads;
- `settingSources`: which of user, project and local settings load (none by default);
- `hooksProfile`: the hooks daemon profile the seat runs, so its guards stay on;
- `model`, `effort`, and `limits`: a wall-clock deadline and a result size cap; a result over the
  cap fails the job rather than being truncated, since untrusted output cut short is still output;
- `isolation`: network (none or named hosts), mounts (read-only inputs, one writable result
  directory), credentials present (default none).

A generic **starter** takes a profile and a job. It validates the profile against the schema,
turns it into Claude Code configuration (flags and a settings file made when the container is
made, never copied into a running one), starts the seat, hands in the job from the coordinator,
waits for the single answer, and ends the seat as in point 7. Flags that work only with `--print`
are not used; which of the rest an interactive seat honours is checked first (Task 1.3), and a
profile field with no working mechanism is left out of the schema rather than accepted and
ignored.

### Standalone tool or part of ccy

Recommendation: build it inside ccy first, as a Go package with no ccy imports (the schema, the
validator and the profile-to-configuration step), and the container, tmux and restore parts in
ccy around it. Reasons: the starter's isolation, record and close all lean on ccy's container
start, managed settings route and restore skip, which a separate repository would have to
duplicate or call; and an interface kept narrow from the start lets the package be moved out
whole if a second user appears. A new repository is the owner's decision, so none is created
here; the move-out is a later, separate step. If the owner chooses a standalone tool, the change
is small by construction: the package moves out unchanged, and ccy calls it through the same
narrow interface.

## Tasks

### Phase 1: Agree

- [ ] ⬜ **Task 1.1**: Settle design points 1, 2 and 9 with the teamchat project and the two open points; record the wording here.
- [ ] ⬜ **Task 1.2**: go-qa-ci review of the agreed plan.
- [ ] ⬜ **Task 1.3**: Check on the installed Claude Code which profile flags an interactive seat honours (`--tools`, `--setting-sources`, `--strict-mcp-config`, `--append-system-prompt`, `--mcp-config`, `--settings`), and whether project hooks and settings can be switched off for one seat while the daemon's hooks, registered by the job's managed settings with `allowManagedHooksOnly`, still run; write the result into the schema's field list.
- [ ] ⬜ **Task 1.4**: Write the job-profile JSON Schema and its tests (a valid profile, each field wrong, an unknown field refused).

### Phase 2: Standby

- [ ] ⬜ **Task 2.1**: The standby state in the sessions record, the request subcommand with its deadline, and the boot restore skipping it; shown in `ccy-sessions`.

### Phase 3: Job seats

- [x] ✅ **Task 3.1**: The start subcommand, with the record written first, and restore skipping job records. (`ccy-sessions job-start` and the `internal/jobs` package; the seat itself starts in Task 3.4, until then the job is kept as failed.)
- [x] ✅ **Task 3.2**: The end: wait for `/clear` to take effect, `/exit`, container removed, tested through fakes. `internal/jobend` works through a `Pane` and an `Engine` interface; the tmux and engine adapters that satisfy them are wired with the seat start in Task 3.4.
- [x] ✅ **Task 3.3**: The deadline and reaper for a job that never answers (`jobs.Reaper`, tested through a fake `Seat`; what runs a pass, and the `Seat` that kills the session and removes the container, come with Task 3.4). Nothing yet moves a `starting` record past its deadline to `failed`; this task carries that. Before the reaper writes or deletes in a record's result directory it checks the directory is under the store's own job directory, since a record is trusted only for its id today. Every failure of the end except a removed container leaves a seat that read untrusted input still running, so after the deadline the reaper kills the session and removes the container whatever `jobend.End` returned, and marks the record failed with the end's error as its reason; a failed end never leaves a record at `starting`.
- [x] ✅ **Task 3.4**: The profile-to-configuration step as data: `internal/jobspec` turns a profile (name, tool allowlist) and a job record into a launch spec, and `Check` refuses an unsafe one before any seat starts. `--tools` is in the command line with exactly the profile's tools, inputs and the job file are read-only, one writable mount (the job's result directory), no Claude state mounted, network none, container removed at exit, and a root-owned 0444 managed deny file in `/etc/claude-code/` that denies exactly the known tools the profile does not name. Check is an equality check: a spec must be exactly what `Build` makes for the profile and record (argv, the three mounts with the result directory derived from the store and the id and never read from the record, the deny file's path and content, a non-root user, no capabilities, no new privileges, a read-only root, memory and pids limits), with its own words for the usual ways first, and it returns a `Checked`, the only thing the engine step in Task 3.4b accepts. Each refusal is a test. `KnownTools` lists today's tools; a tool Claude adds later is covered by `--tools` alone, and the seat has no MCP servers because no Claude state is mounted. S1 and S4 are claims until Task 3.5 shows on an engine host that Claude Code reads a drop-in in `managed-settings.d` and that an interactive seat honours `--tools` (its test lists the real tools): no seat is started anywhere before that. Job creation copies the job file and the inputs into the job's directory in the store, owner only, refusing a link or anything that is not a regular file or a directory (a file is opened without following a link and must be the one checked, and a copy is bounded to 64 MiB, 1000 files and 8 directories deep), and `Build` derives all three paths from the store and the id and refuses a record naming any other, so a seat never sees a path the caller chose. No bash launcher change.
- [ ] ⬜ **Task 3.4b**: The engine invocation: it replaces `noSeatYet`, the starter that starts nothing, by starting a container from a `jobspec.Checked` (it needs a host with a rootless engine to be run or checked). It checks the record's result directory is under the store's job directory before it mounts it. It also writes the tmux and engine adapters for `jobend`'s `Pane` and `Engine`: the container name is derived from the job id (the record has no container field), the pane's `Text` is the conversation area only (no status line, clock or cost counter) so the changed-screen check is stable, the adapters' constructors never return a typed nil inside a `Pane` or `Engine` (the end's nil check would pass it), a positive fresh-session signal is used where the engine can give one, and a test has a screen that changes without clearing and the end fails. The wiring moves the record to `ending` (`Store.Ending`, with the end's own deadline) when the answer is recorded, before anything is typed into the seat and before `jobend.End` runs, with a deadline shorter than twice the reaper's period so a failed end does not leave a running seat for long, so a failed end leaves a record the reaper stops and fails past that deadline; a test where the end fails and the reaper then stops the seat belongs where the two pieces first meet. An unreadable record's seat is never stopped by the reaper (it names the job and says so); stopping it by id once the job's directory is older than the longest deadline is left to this task. The guarantee of a job is the removed container; `/clear` is defence in depth.
- [ ] ⬜ **Task 3.5**: The first profile, for the untrusted-data reader, and its end-to-end check on a host with a rootless engine. The seat user (65534:65534) must be able to read the copies and write only the result directory, which are owner-only and made by the host user, so the host check also decides whether a rootless engine's user mapping (keep-id, or a chown at copy time) is the answer; that is a `Spec` field and `Check` requires it when it is decided. The host check also shows the managed drop-in is read, that an interactive seat honours `--tools`, and lists the real tools. Each isolation field is proved from inside the seat, one test per field, and a field with no such test is left out of the schema: a tool not named is absent; with network none a connection attempt fails; a credential not named is in neither the environment nor the filesystem; a write outside the result directory fails; a second answer is refused.

## Success Criteria

- [ ] A job seat started, answered and ended leaves no running session, no resumable record and no persistent Claude state.
- [ ] A test fails if a restore, restart, boot or team start would resume a job record.
- [ ] A seat on standby is not resumed at boot, and is resumed with its conversation when woken.
- [ ] A job that never answers ends as a reported failed job.
- [ ] A tool the job kind does not name is absent in the job seat.

## Delivery & Milestones

- Not delivered.
