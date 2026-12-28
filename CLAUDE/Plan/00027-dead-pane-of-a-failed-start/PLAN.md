# Plan 00027: dead pane of a failed start

**Status**: In Progress
**Created**: 2026-12-19
**Owner**: dev
**Priority**: High

## Overview

Issue 102: a launch that is refused ends at its "did not start" pane, a tmux session whose only
pane's process has exited. The restore reads that session as already running and skips it, the
list shows it as detached, and nobody can start the seat until a person presses Enter in the pane,
which an agent seat may not do. On one install 97 such panes held names, and later starts made `-2` to
`-8` duplicates beside them. It blocks unattended restores.

A session is dead when every pane it has is dead (`#{pane_dead}`): no process, so no container and
no agent. A session with any live pane is never dead, so nothing running is ever closed.

A dead session is not only a failed start: a seat quit on purpose in a kept pane reads dead too,
and the restore starts it again. That is wanted: a record saying restore means the seat runs
after a restore; whoever wants one down forgets it or turns its restore off. The closed pane's
text is the only record of why a start failed, so the restore reads its last lines (bounded,
nothing token-shaped) before closing and says them after, and reads the session again just before the close so a pane
that came back to life is left alone.

## Goals

- The restore closes a dead start's session and starts the session; a dry run says it would.
- The list shows such a session as "not started", and one pane that tmux cannot report on never
  fails the whole list.

## Non-Goals

- Failover reusing a dead pane, and forgetting the dead `-2` to `-8` duplicates that older starts
  left beside live copies: separate units under the issue.

## Tasks

### Phase 1: the restore and the list

- [x] ✅ **Task 1.1**: `Tmux.DeadSessions` (every pane dead), tested first with fakes: one live
  pane among dead ones keeps the session live; a name with a space; no server; a line it cannot
  read is an error.
- [x] ✅ **Task 1.2**: the restore takes dead sessions out of its live set, closes them and says
  so; a dry run says "would close"; a live pane's session is skipped and never closed.
- [x] ✅ **Task 1.3**: the list and the card read "not started"; a failing dead-pane question is
  said and the list is still shown.

### Phase 2: what a real server shows

- [x] ✅ **Task 2.1**: a real-tmux test of a session whose command exited and was kept
  (remain-on-exit), beside a running one and one a person named with a space. The kept dead pane
  reads as not running and parses in every listing (tmux 3.5a here, 3.4 on the forge). What broke
  the list was the space: `list-sessions` was split at spaces, so the list failed with the
  `strconv.Atoi` error the peer report named and the birth listing cut the name short. Red on both
  architectures in run 52163803428. Every format now ends the name with `:`, which tmux never
  leaves in a name, and `project_tmux_name_field` and `ccy-bash-tmux-name-field` refuse any other
  form but the name alone. The test polls with a short sleep for the real process to exit, and
  asserts the last answer by name.

### Phase 3: a pane the wrapper holds

The wrapper keeps a failed start's pane open with `read`, so tmux reads it as alive and the
restore skipped it. The wrapper now sets a pane option before holding, and "over" is dead or
marked, in one query that the restore, `forget` and the list share. A pane held by an earlier
wrapper carries no mark and still needs Enter.

- [x] ✅ **Task 3.1**: a real-tmux test over both wrappers, failed and unattended, red before the
  fix; a live command showing the held line stays running.
- [x] ✅ **Task 3.2**: the wrappers set the mark; `forget` closes a held session and removes the
  record.

The mark is a tmux pane option (tmux 3.0 or newer). An older tmux refuses it, the wrapper's
refusal shows above the held lines, and the pane still needs Enter. The first test commit of
phase 3 does not build (a wrong import), so a bisect stops on it; history is not rewritten.

### Phase 4: the commands that go by session name

"Is this session over" was decided three ways: a tmux query, the screen's text and the session's
name alone. Phase 3 moves restore, `forget` and the list to the query; the screen readers already
see a held pane. These go by name and still count a held session as there (issue 363):

- [x] ✅ **Task 4.1**: the name a new session gets. A person meets this by starting again after a
  failed start: the new session is numbered `-2`. Red runs 52176222995, and by plant
  52181046569 and 52181116888.

- [x] ✅ **Task 4.2**: the attach choosers, which offer it as `not started`; attaching shows the
  error and Enter ends it. Red by plant, run 52181046569.

- [x] ✅ **Task 4.3**: retire, declare and re-token count a held session as not running. Red by
  plant, runs 52181046569 (retire, declare) and 52182453709 (re-token). The other commands are
  sites of Task 4.4.

- [ ] ⬜ **Task 4.4**: the class, "a command judges a session present by its name alone". No
  detector can express it while the tmux list gives a held session like any other. What would
  make it unwritable: the commands that choose by presence call one function that lists only the
  running sessions (`tmuxccy.Running`), and the full list is left to the views that show a held
  session. Each task below starts with a fixture holding a held session, seen red, then moves
  its site to `Running` or says in the code why that site needs every session.
  `teams/offerrow` asks the server once for each row, which suits a menu of a few rows and is no
  model for a longer list.

  - [x] ✅ **Task 4.4.1**: adding a seat to a running session (`teams/hot/add`), red in run
    `52186907376`.
  - [x] ✅ **Task 4.4.2**: routes (`sessions/routes`), red in run `52188437806`. The
    `sessions` test harness answers "none is over" unless a test says otherwise.
  - [x] ✅ **Task 4.4.3**: end-stopped (`sessions/endstopped`) keeps every session, since a held
    one is stopped; a test pins that it is ended, seen red with the running list planted in
    run `52190635504`.
  - [x] ✅ **Task 4.4.4**: set-going (`sessions/setgoing`) keeps every session, so a held pane is
    judged and its stop reason told; pinned, seen red with the running list planted in run
    `52190646091`.
  - [x] ✅ **Task 4.4.5**: wind-down (`sessions/winddown`, `teams/winddown/windstep`), each of
    the two sites with its own fixture. A host wind-down leaves a held session out, red in run
    `52190671019`; a team wind-down keeps every session, so a held pane's verdict says why,
    pinned and seen red with the running list planted in run `52191427388`.
  - [x] ✅ **Task 4.4.6**: stop (`ccylaunch/stop`, `sessclose`) keeps every session, since a held
    one is still there to be closed; each site pinned by its own fixture and seen red with the
    running list planted, runs `52192264123` and `52194567224`. Both test stages take minutes
    because the planted packages bring `ccylaunch`'s slow tests into scope; neither pin waits.
  - [x] ✅ **Task 4.4.7**: the restart of the VM (`sessions/restartvm`), red in run
    `52192640267`.
  - [x] ✅ **Task 4.4.8**: the seat pass (`sessions/seatpass`) keeps every session, since a held
    one still has its name; pinned, seen red with the running list planted in run `52193873211`.
  - [x] ✅ **Task 4.4.9**: verify (`sessions/verify`) keeps every session, so a held pane is judged
    by what it says; pinned, seen red with the running list planted in run `52195442943`.
  - [ ] ⬜ **Task 4.4.10**: the board (`teams/board/collect`) keeps every session, so one holding
    only a failed start can be attached; each reader that acts on an agent asks which those are.
    Done: a team shutdown on this host, red in run `52200186563`; a teamchat team's seat held
    under a failed start's name, red in run `52202297631`, and for its wind-down in run
    `52204403609` with the held sessions dropped after they are read; restarting an agent-bus
    team, red in run `52206762362`; planted in runs `52207802462` (the words, the no-wait pin and
    the unreadable list red) and `52208314408` (the unreadable list's words). An agent-bus team's wind-down
    keeps every session: it reads each pane and fails a held one by name
    (`TestAPaneHeldAfterAnUnattendedStopFails`); it never reads the held list. The wind-down,
    restart-VM, team shutdown and team restart sites are tested with the pane a held session shows
    (`TestWindDownWithAHeldPaneHasNoLiveSession`, `TestRestartVMWithAHeldPaneHasNoSession`, and
    the shutdown, teamchat wind-down and restart tests), green in run `52212899825`, red in run
    `52213285110` on both architectures under one combined plant, each package's tests red at its
    own site. A held pane of a claude that ran and ended in error is not tested. The start offer
    (`picker/offers.go`, through `board.HoldsLiveSeat`) counts no held session as holding a seat.
    The readers of the board's session answers, under `internal/teams/`, and what each does with a
    held session:
    - Ask which are over, and act on no agent of one: `board/snapshot.go:206` (start offer),
      `picker/addrunning.go:65` (add, take over), `shutdown/shutdown.go:328` and
      `shutdown/v2host.go:199` (take-down), `restart/jobs.go:178` (restart).
    - Display: `board/collect.go:599` and `board/v2.go:149` show its name without `(stopped)`;
      `board/table.go:131` and `board/graph.go:146` print the column.
    - Attach, which keeps every session: `picker/menu.go:314` and `:322`, `seats/seats.go:100`
      and `:109`.
    - Seat lock: `board/v2holder.go:108` makes a row a holder only for a held lock, and
      `picker/menu.go:142` then offers attach (`picker/keys.go:73`) and remove (`keys.go:134`);
      `shutdown/v2host.go:223` closes only holders whose lock is held (`:131`). Each goes by the
      lock, whatever the panes say. A row with a free lock offers neither.
    - Record only: `seats/seats.go:234` turns restore on or off.
    - Add: `picker/addrunning.go:280` picks `row.Record`, offered only when it runs (`:36`).
    - Wind-down, which keeps every session: `winddown/winddown.go:366`.
    - `board/snapshot.go:292` `addDesired` gives a seat to a listed session's membership, over
      or not: Task 4.4.15.
  - [ ] ⬜ **Task 4.4.15**: a held session's leftover membership takes its seat over another
    session's record (`discover/discover.go:89`), so the readers above can see the held name where
    a running session also holds the seat. Which
    session a wind-down, a take-down and a restart then act on is the owner's to decide, with
    Task 4.4.14. Today's answer is pinned, no behaviour changed: the board names the held session
    (`TestAHeldSessionsMembershipStillTakesTheSeatFromARunningOne`), a take-down leaves the
    running one alone (`TestATakeDownLeavesARunningSessionWhoseSeatAHeldMembershipNames`) and a
    wind-down goes to the held name (`TestAWindDownGoesToTheHeldNameOnARunningSessionsSeat`).
  - [x] ✅ **Task 4.4.11**: re-attaching from the team chooser (`teams/chooser/reattach`) keeps
    every session, since a held one is attached to read what failed; its test was red in run
    52197222869 with a re-attach reading running sessions only.
  - [x] ✅ **Task 4.4.12**: the team picker's running sessions (`teams/picker`, `teams/hot`). The
    seat's menu treats a held session as not running, red in run `52226357419`, reading it from the
    board's one tmux list; attaching and the seat's other lines read every session. Hot control
    leaves a held cc session out of its session list and refuses adding or moving it, red in runs
    `52227305172` (list), `52229890162` (the screen's view) and `52233346758` (add, move and the
    teamchat listing). Wind-down is unchanged (`TestAPaneHeldAfterAnUnattendedStopFails`,
    `TestWindDownWithAHeldPaneHasNoLiveSession`).
  - [ ] ⬜ **Task 4.4.14**: whether a held cc session counts when its team is taken down is the
    owner's to decide. Until then it counts
    (`TestTakingATeamDownStillCountsAHeldCCSession`).
  - [x] ✅ **Task 4.4.13**: shutting down a team in a container (`teams/shutdown/lxc`), red in
    run `52197992565`: a session holding only a failed start has no agent to shut down. A
    container whose held sessions cannot be read is unreachable; with every session read again,
    both tests were red in run `52198904040`.

  These keep the full list, by design: `sessions/table` shows a held session as `not started`;
  `sessions/forget` and `sessions/restore` close a held session, so they must see it;
  `teams/sessionname` leaves held sessions out itself (Task 4.1).

A later unit of its own, not started here: issues 103 and 112, one fault.

## Success Criteria

- [ ] A restore after a failed start starts the session with nobody pressing Enter.
- [ ] `ccy-sessions --list` shows every session, the dead one as "not started".

## Delivery & Milestones

- Not delivered.
