# test-ccy-teams: the seats layer

The suite `scripts/test-ccy-teams.bash` of fedora-desktop tested `--teams <seat>@<team>[,...]` and the
headless Quick Launch in three layers. This table is the first: `lib/agent-bus-seats.bash` against
fakes of agent-bus, ccy-teams, pingbus, podman and date, with the argument handling, the restart and
restore replay and the re-attach offer that sit beside it. The launcher layer (the real launcher's
refusals before anything runs) and the Quick Launch layer follow on branches of their own. Nothing in
ccy tested this layer before, so every row was MISSING and each is a Go test in
`internal/ccylaunch/teamsseats_test.go` or `teamsargs_test.go`.

| Case | The ccy test that asserts it |
| --- | --- |
| Check: prints the canonical list, is given the list as one argument, passes on 64 and 78, refuses an empty or two-line answer (78) | `TestSeatsCheckIsTheListValidatedOnTheHost` |
| Check: no agent-bus, an agent-bus list is refused 78 naming the play; a teamchat list is checked without it | same test |
| Check: attended keeps a team alone for the chooser; unattended asks for every seat named (`--resolved`) | same test |
| Resume: a plain seated launch adds the recorded `--resume`; the relaunch value, the list and the list as given are passed; a refusal is the launch's code with CLAUDE_ARGS untouched and names the plain launch; an answer without a count is refused 78 naming the verb | `TestSeatsResumeTakesBackTheWordsTheSeatsRecorded` |
| Take, with a list in ccy's tmux: the label, the read-only relabelled mount and the marker; membership first, then the seat take, then the launch block; launch-args gets the relabel and the launcher's three mount arrays | `TestSeatsTakeTellsTheContainerAboutTheBus` |
| Take: the retired PINGBUS_SEATS variable and ccy-seats label are absent; CHANGED lines and the block go to stderr; unattended passes `--no-prompt`; 75 and 78 are passed on, a held seat shows no block; a failing block stops the launch with its code | same test |
| No list, in or outside ccy's tmux: PINGBUS_MEMBERSHIP=off, no v1 kit, nothing called; a list outside tmux names the membership after the container; no SELinux relabel gives a plain `:ro`; `--no-bus` has no mount | `TestSeatsALaunchWithNoListIsAPlainSession` |
| `--no-bus` and a launch on no team remove the membership an earlier session left under the same tmux name; outside tmux nothing is removed; a launch on the bus leaves it to membership-init | same test |
| `--no-bus` with seats is refused 64 before any seat is taken; a membership that cannot be written stops the launch before any seat; a session that cannot be named stops it | same test |
| Disconnect: after the container pingbus is asked, with the seats, the session and the launch's start; not run for a plain session, `--no-bus`, no kit or a checkout with no seats; outside tmux the report is the container's name; a failure is said and is not the launcher's | `TestSeatsOnceTheContainerHasGonePingbusTellsWhatEndedWithoutAGoodbye` |
| Disconnect: Ctrl-C mashed during the cleanup does not stop pingbus; SIGINT and SIGHUP are the launcher's again afterwards; no cleanup before a launch runs nothing | same test |
| Disconnect: a pingbus that hangs is ended at the bound, said, and not the launcher's; the bound defaults to the launcher's own 60 s | `TestSeatsTheBoundOnPingbusIsTheLaunchersOwn` |
| Hangup (a closed tmux window): the container is stopped first, then pingbus runs to its end; ccy-teams is told the container still ran; the owner-only disconnect log says so | `TestSeatsAHangupStopsTheContainerThenTellsTheTeams` |
| A container already gone is told by its exit status (75), not stopped, and the log names that status; a pingbus failure and an unaskable container are logged, said, and the teams are still told | `TestSeatsAContainerAlreadyGoneIsToldByItsExitStatus` |
| `--teams <list>` and `--teams=<list>` become `--teams <canonical>`, the rest untouched; after `--` it is left alone | `TestTeamsFlagIsRewrittenToItsCanonicalList` |
| A restore replays `--teams` (both spellings), a restart keeps it and its list (one or two teams), a plain launch stays plain | `TestTeamsARestartOrRestoreKeepsTheTeamsAndAPlainLaunchStaysPlain` |
| Re-attach offer: with no `--teams` every detached session is offered and starting a new one is a row; with `--teams` only the sessions holding a seat, with the seats column and why; no match opens no picker and says so; a seat only open elsewhere is named | `TestTeamsTheReattachOfferKeepsTheTeams` |
| The launch's `--teams` is read from its arguments, from `--teams=`, never after `--` | `TestTeamsTheLaunchsTeamsAreReadFromItsArguments` |
| Picker rows: name, state, directory; the extra column sits before the directory and is absent when not given; an attached session says open elsewhere | `TestTeamsThePickerRowsAreNameStateAndDirectory` |

Left to the next two layers, from the same suite: the launcher's refusals before anything runs
(lines 651 to 783), and Quick Launch with the headless key check and the launcher wiring (lines 784 to
the end).

MISSING rows left in this layer: none.
