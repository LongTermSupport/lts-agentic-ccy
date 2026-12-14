# test-ccy-teams: the launcher layer

The second layer of `scripts/test-ccy-teams.bash` of fedora-desktop (the first is
[test-ccy-teams-seats.md](test-ccy-teams-seats.md)): the real launcher, laid out as the install lays
it (the Go front as `claude-yolo`, the launcher beside it as `claude-yolo.bash`, and its `lib/`),
refuses a bad `--teams` before anything runs. The engine and the SSH tools are stubs that record and
refuse every call, so a launch that reaches one is seen; agent-bus and ccy-teams are the fakes of the
seats layer. Nothing in ccy tested this layer before, so every row was MISSING and each is a Go test in
`internal/ccylaunch/teamslauncher_test.go`.

| Case | The ccy test that asserts it |
| --- | --- |
| The Go front builds, and the installed launcher's sibling `claude-yolo` is the front, not the launcher itself | `TestLauncherIsTheInstalledOneBesideTheGoFront` |
| A plain launch needs no agent-bus installed | same test |
| A bare `--teams`, `--teams --headless`, `--teams= --headless` and `--headless --teams --prompt go`, with nobody to choose: exit 64, it says choosing a team needs a terminal and to name the team, only the check ran on the empty list, and no chooser | `TestLauncherABareTeamsFlagWithNobodyToChooseIsRefused` |
| An explicit `--teams` never asks ccy-teams to choose | same test |
| `--teams` given twice, and `--teams=` then `--teams`: exit 64, it says one flag carries every seat, nothing ran | `TestLauncherTeamsGivenTwiceIsRefusedBeforeAnythingRuns` |
| The unquoted-space form (`--teams a, b`): exit 64, its trailing comma is named, nothing reached claude or the engine | same test |
| Seat check's 64 is the launch's exit code, agent-bus was asked to check the list and nothing else, no SSH, engine or token work | `TestLauncherTheSeatChecksExitCodeIsTheLaunchs` |
| Seat check's 78 (a team not running here) is the launch's exit code | same test |
| `--teams` with `--continue`, `-c` or `-- --continue`: refused 64 before anything runs, naming the plain seated launch | `TestLauncherContinueWithSeatsIsRefusedNamingThePlainSeatedLaunch` |
| agent-bus not installed, an agent-bus team: 78 naming play-agent-bus.yml; a teamchat team goes on to the next check | `TestLauncherWithoutAgentBusOnlyATeamchatTeamGoesOn` |
| An accepted list goes on to the next check; seat check got the list as given and take was not yet called | `TestLauncherAnAcceptedListGoesOnAndAPlainLaunchCallsNothing` |
| A team alone with nobody to choose: the chooser is told nobody is there and its seat checked; the chooser refusing a genuine choice is the launch's 64 | same test |
| A plain launch in a checkout with seats goes on as before with no agent-bus call at all | same test |

Left to the next layer, from the same suite: headless Quick Launch with the saved choices and the
headless key check, and the launcher wiring (the suite from its "headless Quick Launch" section to the
end).

MISSING rows left in this layer: none.
