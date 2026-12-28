# Design: one command surface (draft for review)

Issue #280. Nothing here is built. `seat-1`, `team-A` are placeholders. "Today" below is read from
the code, not from a run.

## 1. Today

| Case                   | Commands that do it                                                                                                          |
| ---------------------- | ---------------------------------------------------------------------------------------------------------------------------- |
| Start a seat           | `ccy --teams seat-1@team-A`; the `ccy-sessions` or `ccy-teams` picker; `ccy-sessions declare`, then `restore NAME`           |
| Restart a stopped seat | `ccy-sessions restore [NAME]`; `ccy-teams seats recent` (a seat no session holds); plain `ccy --teams`                       |
| Restart a running one  | `ccy-teams restart team-A` (a team); `ccy-sessions retoken NAME TOKEN` (one); `ccy-sessions restart-vm` (all, with a reboot) |
| After a reboot         | the boot units: `restore`, `set-going`, `restart-vm --post-boot` (which verifies only after a `restart-vm`)                  |
| Switch token           | `ccy-sessions retoken`, `record-token` (cc only, run by cc), `failover`; `ccy --token` at a new start                        |
| See what runs          | `ccy-sessions -l`, `token-report`; the `ccy-teams` overview, `--graph`, `session list`                                       |
| Stop                   | `ccy --stop` (`--retire` also removes the record); the picker's close and End; `end-stopped`; `ccy-teams shutdown`           |

Sources: `internal/sessions/usage.txt`, `internal/teams/usage.txt`, the launcher's help in
`files/var/local/claude-yolo/claude-yolo`.

Where it confuses:

- **`ccy-teams restart` starts no stopped session.** It restarts the team's live sessions: each is
  closed (`/compact`, then `/exit`) and started again from its record, a `cc` session excepted,
  which is left running (Plan task 1.3). A member with no session, on another machine or in an LXC
  container is named and left. Its help opens with the agent-bus
  behaviour (in place, through the supervisor; stopped ones started), which is refused today.
- **A verb that does nothing.** `ccy-teams restore` is refused for every team
  (`internal/teams/app.go`, `dispatch`); its help says it is refused for a v1 team and still
  describes restoring a homeserver backup. `ccy-sessions restore` starts sessions.
- **Same word, two behaviours.** `ccy-sessions wind-down` compacts; `ccy-teams wind-down` tells the
  agents to commit and stop, then compacts the large sessions (`Summary` in
  `internal/teams/winddown`, which its help carries).
- **Team or seat.** A restart is offered by name for a team only. One running session is restarted
  as part of something else: `retoken`, the token failover, or a launch's `--max-age`.
- **`restore --dry-run`** prints on stderr a line for every record it judges (`would start`,
  `skip`, a failure's sentence, and for a running one what restore would do if it were not), so the
  one that matters is lost. On stdout it prints `would fail <name>: <why>` for each record that
  would fail (`internal/sessions/restore.go`) and, with no NAME, also `would start …` and
  `would not start …` for seats in the seat checkouts, including one a record starts under another
  team (`internal/sessions/seatpass.go`, `seat` and `notStartedSeat`). Its help names all three
  kinds of line (Plan task 1.4).

## 2. Proposed surface

`ccy` starts a session in the current checkout. `ccy-sessions` acts on sessions that exist or are
recorded, one or a team's. `ccy-teams` defines teams and seats and runs the homeserver.

| Case                             | One verb                                                  |
| -------------------------------- | --------------------------------------------------------- |
| Start a new seat                 | `ccy --teams seat-1@team-A` (unchanged)                   |
| Start or restart a recorded seat | `ccy-sessions restart NAME` or `--team team-A`            |
| After a reboot                   | `ccy-sessions restore` (unchanged; the boot unit runs it) |
| Switch token                     | `ccy-sessions retoken NAME TOKEN` (unchanged)             |
| See what runs                    | `ccy-sessions status [--team team-A]`                     |
| Stop                             | `ccy-sessions stop NAME` or `--team team-A`               |

`NAME` is the session name, not the seat.

- `restart` starts a stopped session and, for a running one, does what the team restart and
  `retoken` do today: close it and start it again, resuming its conversation (a `cc` session is
  left running by the team restart). One with no conversation to resume is left running and
  reported. Starting the stopped ones of a team is new
  behaviour, not a rename.
- `stop` closes the session and then does what `restore-off` does today, so it does not come back at
  the next boot; `restart` turns restore on again. `restore-off` stays, for a session that is to keep
  running. Removing the record stays the picker's End, `forget` and `end-stopped`.
- `check` needs no new verb: `restore --check` stays.

Migration: `restore` and `restore NAME` keep working as they do, for the boot unit and the plays;
`restart` is the verb a person is told. `ccy-teams restart` and `shutdown` forward to
`restart --team` and `stop --team`, and `ccy-teams wind-down` to `ccy-sessions stand-down --team`,
each naming the new verb once. `ccy-teams restore` stays the refusal it is, with its help
corrected. A forwarder goes only on the owner's word.

## 3. Output for a person

One line per seat: name, state, why, and the one safe next command.

```
NAME           SEAT            STATE     WHY                      NEXT
ccy-project-a  seat-1@team-A   running
ccy-project-b  seat-2@team-A   stopped   its pane exited          ccy-sessions restart ccy-project-b
ccy-project-c  seat-3@team-A   blocked   token used up until <t>  ccy-sessions retoken ccy-project-c <token>
1 running, 1 stopped, 1 blocked
```

`restore --dry-run` puts the same table (`would start` / `already running` / `would fail`) on
stderr, in place of its prose; its stdout stays as it is, the seat lines included. The command
line a restore replays stays unprinted, as today.

Kept word for word, since programs may read them: `restore --dry-run` stdout
`would fail <name>: <why>`, `would start …` and `would not start …`;
`restore --check` `<name> RESTORABLE` or `<name> UNRESTORABLE <why>`; the `verify-restore` lines;
`declare`, `retoken`, `forget` result lines. `status` prints the table too; a `--json` form is
added before any program is asked to read it.

## 4. The bare `--teams` record defect

The reported case is fixed (issue #117, changelog 3.124.688): the launcher replaces a bare
`--teams` with the seats the chooser picked before it enters tmux, and the Go record writer
(`registry.Store.Write`) refuses arguments a restore would not replay. A restore has further
refusals (the checkout, the token's name, the seat list) that the writer does not apply.

The Go writer is not the only one. A `ccy` session's record is first written, and later rewritten
for network, SSH key and compose answers, by the launcher's bash `ccy_registry_write`
(`lib/session-registry.bash`), which does not apply that refusal. `PutRaw` also does not judge: it
puts back, byte for byte, a record that was read.

For a bad record already on disk the detector is `ccy-sessions restore --check`, with limits: it
judges nothing when the restore unit is not enabled, and skips no-restore and opencode records.

## 5. Compatibility, and restarting seats today

Infrastructure plays call ccy commands (sessions, restore, restart). So:

- A renamed or reworded verb keeps its old spelling as a deprecation alias for at least one release.
- Lines that programs read stay word for word (section 3).
- Before any build, those plays are read for every command and output line they use.

### Restart procedure for the person operating the host

1. See what runs: `ccy-sessions -l`.
2. Ask what a restore would refuse: `ccy-sessions restore --check`. Fix each `UNRESTORABLE` line by
   the reason it gives.
3. A team's running sessions: `ccy-teams restart team-A`. It lists what it will do and asks. Read
   the list before saying yes: a `cc` session is named there as left running.
4. A stopped session: `ccy-sessions restore NAME`; once the boot's set-going unit has run, then
   `ccy-sessions set-going NAME`. A record marked no-restore is skipped.
5. A token that is used up: `ccy-sessions retoken NAME TOKEN --dry-run`, then without it.
6. Check: `ccy-sessions verify-restore --wait 300` after a restore; `ccy-sessions -l` otherwise.

## 6. Phases and open questions

Phases: (1) the `restore --dry-run` table; (2) `status`; (3) `restart` and `stop` with `--team`;
(4) forwarders.

| Question                                                          | Recommended default                                      |
| ----------------------------------------------------------------- | -------------------------------------------------------- |
| New verbs on `ccy-sessions`, or a new front command?              | `ccy-sessions`: no new name to learn                     |
| Is wind-down (commit and stop) a session verb or a team one?      | Session verb, `stand-down`; `wind-down` stays compaction |
| Does a team restart close a running `cc` session? (Plan task 1.3) | It leaves it running and says so: built by task 1.3      |
| Does the bash record writer apply the replay refusal?             | Yes, when the writer is ported to Go                     |
| Do forwarders ever go?                                            | Only on the owner's word                                 |

Not verified: nothing was run against a real session; the plays were not read. Task 1.3 settled by
test, on fakes, that a teamchat restart closed a `cc` session; it now leaves one running.
