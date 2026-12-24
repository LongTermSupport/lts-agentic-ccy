# Design: one command surface (draft for review)

Issue #280. Nothing here is built. `seat-1`, `team-A` are placeholders.

## 1. Today

| Case                   | Commands that do it, or look as if they do                                                                  |
| ---------------------- | ----------------------------------------------------------------------------------------------------------- |
| Start a seat           | `ccy --teams seat-1@team-A`; `ccy-sessions` picker, new session; `ccy-sessions declare` then `restore NAME` |
| Restart a stopped seat | `ccy-sessions restore NAME`; `ccy-teams restart team-A` (whole team); the plain `ccy --teams` launch        |
| Restart a running one  | `ccy-teams restart team-A` only                                                                             |
| After a reboot         | `ccy-sessions restore`, `set-going`, `verify-restore` (run by the boot units)                               |
| Switch token           | `ccy-sessions retoken NAME TOKEN`; `record-token` (cc only, run by cc); `ccy --token` at a new start        |
| See what runs          | `ccy-sessions -l`; `ccy-teams` overview; `ccy --list`                                                       |
| Stop                   | `ccy --stop`; picker End; `ccy-sessions end-stopped`; `ccy-teams shutdown team-A`                           |

Sources: `internal/sessions/usage.txt`, `internal/teams/usage.txt`, the help in
`files/var/local/claude-yolo/claude-yolo` (`--teams`, `--stop`, `--token`).

Where it confuses:

- **Same word, two things.** `ccy-sessions restore` starts sessions; `ccy-teams restore` restores a
  team homeserver from a backup.
- **Same word, two behaviours.** `ccy-sessions wind-down` compacts; `ccy-teams wind-down` tells the
  agents to commit and stop, then compacts.
- **Team or seat.** Restart exists for a team, not for one seat.
- **`restore --dry-run`** prints a `would start <whole command>` line for every record, so the one
  that matters is lost among them.

## 2. Proposed surface

`ccy` starts a session in the current checkout. `ccy-sessions` acts on sessions that exist or are
recorded, one or a team's. `ccy-teams` defines teams and seats and runs the homeserver.

| Case                             | One verb                                                                                                     |
| -------------------------------- | ------------------------------------------------------------------------------------------------------------ |
| Start a new seat                 | `ccy --teams seat-1@team-A` (unchanged)                                                                      |
| Start or restart a recorded seat | `ccy-sessions restart NAME` or `--team team-A`: stopped is started, running restarts at its next idle moment |
| After a reboot                   | `ccy-sessions restore` (unchanged; the boot units use it)                                                    |
| Switch token                     | `ccy-sessions retoken NAME TOKEN` (unchanged)                                                                |
| See what runs                    | `ccy-sessions status [--team team-A]`                                                                        |
| Stop                             | `ccy-sessions stop NAME` or `--team team-A`                                                                  |

`NAME` is the session name, not the seat.

- `restart` on a running `ccy` session is what `ccy-teams restart` does for one today: its
  supervisor restarts it in a fresh container at its next idle moment. A turn in progress is
  waited for; anything still running in the container then ends with it. A running `cc` session has
  no supervisor, so it is named and left: `/exit` it and run the verb again.
- `stop` closes the session and then does what `restore-off` does today, so it does not come back at
  the next boot; `restart` turns restore on again. `restore-off` stays, for a session that is to keep
  running: it is not a second spelling of `stop`. Removing the record stays the picker's End,
  `forget` and `end-stopped`, which keep their names.
- `check` needs no new verb: `restore --check` stays.

Migration: `restore NAME` keeps working as it does, for the boot units and the plays; `restart` is
the verb a person is told. `ccy-teams restart` and `shutdown` forward to `restart --team` and
`stop --team`, and `ccy-teams wind-down` to `ccy-sessions stand-down --team`, each naming the new
verb once. `ccy-teams restore` becomes `ccy-teams restore-server`. While its alias lives, the
mistyped session restore that the rename is meant to prevent can still happen; the alias, like every
forwarder, goes only on the owner's word.

## 3. Output for a person

One line per seat: name, state, why, and the one safe next command.

```
NAME           SEAT            STATE     WHY                      NEXT
ccy-project-a  seat-1@team-A   running
ccy-project-b  seat-2@team-A   stopped   its pane exited          ccy-sessions restart ccy-project-b
ccy-project-c  seat-3@team-A   blocked   token used up until <t>  ccy-sessions retoken ccy-project-c <token>
1 running, 1 stopped, 1 blocked
```

`restore --dry-run` uses the same table (`would start` / `already running` / `would fail`), with the
full command only under `--verbose`.

Read by programs, so kept word for word: `restore --dry-run` stdout `would fail <name>: <why>`;
`restore --check` `<name> RESTORABLE|UNRESTORABLE <why>`; the `verify-restore` lines; `declare`,
`retoken`, `forget` result lines. The table goes where the prose goes today, or behind `status`;
a `--json` form is added before any program is asked to read it.

## 4. The bare `--teams` record defect

Already fixed: issue #117 (changelog 3.124.688). The record writer judges the arguments as restore
will and refuses what restore would refuse, and a bare `--teams` is written with the seats the
chooser picked (`internal/registry/registry.go`, the `--teams` cases).

One writer does not judge: `PutRaw` (`internal/registry/restore.go`), which the token failover uses
to put back, byte for byte, a record it had read. That is as good as what was on disk, no better.

The writer stops new bad records only. For one already on disk (written by an older release,
edited by hand, or refused after a later change to what restore accepts) the detector is
`ccy-sessions restore --check`. No further build is proposed.

## 5. Compatibility, and restarting seats today

Infrastructure plays call ccy commands (sessions, restore, restart). So:

- A renamed or reworded verb keeps its old spelling as a deprecation alias for at least one release,
  `ccy-teams restore` included: the alias does what it did and says the new name on stderr.
- Lines that programs read stay word for word (section 3).
- Before any build, those plays are read for every command and output line they use.

### Restart procedure for the person operating the host

1. See what runs: `ccy-sessions -l`.
2. Ask what a restore would refuse: `ccy-sessions restore --check`. Fix each `UNRESTORABLE` line by
   the reason it gives.
3. A whole team: `ccy-teams restart team-A`. It lists what it will do and asks.
4. One stopped session: `ccy-sessions restore NAME`.
5. A token that is used up: `ccy-sessions retoken NAME TOKEN --dry-run`, then without it.
6. Check: `ccy-sessions verify-restore --wait 300` after a restore; `ccy-sessions -l` otherwise.

A running `cc` session is not restarted by step 3: `/exit` it and run the step again.

## 6. Phases and open questions

Phases: (1) the `restore --dry-run` table; (2) `status`; (3) `restart` and `stop` with `--team`;
(4) forwarders and `restore-server`.

| Question                                                     | Recommended default                                          |
| ------------------------------------------------------------ | ------------------------------------------------------------ |
| New verbs on `ccy-sessions`, or a new front command?         | `ccy-sessions`: no new name to learn                         |
| Is wind-down (commit and stop) a session verb or a team one? | Session verb, `stand-down`; `wind-down` stays the compaction |
| Do forwarders ever go?                                       | Only on the owner's word                                     |

Not verified: nothing was run; `ccy --list` and the `ccy-teams` overview were not compared line by
line with `ccy-sessions -l`.
