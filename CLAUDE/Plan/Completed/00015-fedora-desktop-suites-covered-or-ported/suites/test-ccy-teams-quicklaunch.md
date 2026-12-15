# test-ccy-teams: the Quick Launch layer and the wiring

The third layer of `scripts/test-ccy-teams.bash` of fedora-desktop (after
[the seats layer](test-ccy-teams-seats.md) and [the launcher layer](test-ccy-teams-launcher.md)): the
headless Quick Launch, the summary around ccy-teams, the token a person renews or creates there, a
token mode, the saved choices across versions and formats, a saved file that does not read, the
headless key check, and how the launcher is wired to the seats and the bus libraries. The Quick Launch
block, the key check and the deferred token step are cut out of the real launcher and run with the
real Go front and the real libraries; the prompt, ccy-teams and the question of whether anybody is
there are stand-ins. Nothing in ccy tested this layer before, so every row was MISSING and each is a Go
test in `internal/ccylaunch/teamsquick_test.go`, `teamssummary_test.go`, `teamsquicksaved_test.go` or
`teamswiring_test.go`.

| Case | The ccy test that asserts it |
| --- | --- |
| Quick Launch block found in the launcher; headless with saved choices: taken, no prompt, the banner on stderr and nothing on stdout; interactive still asks | `TestQuickHeadlessTakesTheSavedChoicesAndNeverPrompts` |
| Headless with no key and no network saved: those are the choices, the default network without detection (not `--no-network`); interactive keeps detection; no saved token, or no saved choices: refused with no prompt and it says how to launch instead | same test |
| Choices a container rewrote: refused headless at pin level max, naming the file and the approve verb and told to the coordinator; interactive with no terminal does not take them and asks each choice; at the default level a restore takes them, warns and tells the coordinator; a launch-choice flag skips the block | `TestQuickChoicesAContainerRewroteAreNotTakenUnattended` |
| A saved team is not launched into, replayed or recorded by a headless launch, a launch with nobody to ask, Ctrl-D or a restore; the rest of the choices are still taken and it says so; the summary says no team | `TestQuickASavedTeamIsOnlyTakenByAPersonSayingYes` |
| Interactive: the summary shows the team, seat and role; y or a bare Enter brings the team (several seats together, CCY_SEATS set for the launch's one take); n brings no team and no saved choice | same test |
| A launch on no team (`--no-bus`, `--opencode`) is asked as usual, takes the choices on a yes, never the team, keeps it to write back, shows no Team line and records nothing; a launch with the bus keeps nothing aside | `TestQuickALaunchOnNoTeamKeepsTheSavedTeamToWriteBack` |
| A quick-launched team goes into the session's own record, as does a list of two; none for a launch with no session of its own, an explicit `--teams`, or no saved team; a record that cannot be written stops the launch | `TestQuickATeamGoesIntoTheSessionsRecordAsAnExplicitOneDoes` |
| Saved with no team: none launched, the summary says none; an explicit `--teams` overrides and hides the saved team; only `--teams` given still offers Quick Launch; the launcher saves the team it launched into | same test |
| The summary loop around ccy-teams: accept keeps defaults and takes teams and roles; a token, key or network line asks its question and shows the summary again; `--teams` given skips the teams and the call says so; the saved defaults are the call's arguments; leaving it ends the launch quietly | `TestQuickSummaryIsALoopAroundCcyTeams` |
| A token renewed or created in the summary before the GitHub step is recorded for after it with no internal error; a valid token picked after drops the request; after the GitHub step a renew makes the token at once | `TestQuickSummaryATokenRenewedOrCreatedThereIsMadeAfterTheGitHubStep` |
| The launcher's deferred step makes the recorded renew or create and launches with the new token, a cancelled create ends the launch, nothing recorded makes nothing; the GitHub step is marked done right after it and the caller's value is dropped first | `TestQuickTheLaunchMakesTheRecordedTokenAfterTheGitHubStep` |
| `--update-token NAME`, `--update-token=NAME` and `--create-token` make a token and nothing else: no summary, no team, bus or seat step, the saved choices not taken; each says what it does on its first line; with `--teams`, with each other, or with no name they are refused before anything runs | `TestQuickATokenModeMakesATokenAndNothingElse` |
| Another ccy version in the same format: choices taken, file kept, no discard announced, interactive still offers them; same version with another hash: warned and kept | `TestQuickAcrossCcyVersionsTheChoicesAreKeptWhileTheFormatIsUnchanged` |
| Another format, no format line, or a format-2 file missing a key (named): not taken, refused headless, file kept; a missing key is not filled from the environment | same test |
| A file the front cannot read: headless refused, file kept, cause shown, "it is kept"; interactive asks again; a malformed line is refused with the line and path named, the file kept as it was and nothing in it run | `TestQuickASavedFileThatDoesNotReadIsKeptNeverDeletedOnAGuess` |
| Headless: a key with no passphrase accepted, one that needs a passphrase refused naming ssh-add; interactive is not this check's business | `TestQuickHeadlessRefusesAKeyThatNeedsAPassphraseBeforeLaunch` |
| agent-bus-seats and agent-bus-membership are in CCY_LIBS and sourced; `--help` documents `--no-bus` and `--teams`, the did-you-mean list knows both; the take call passes `--no-bus` and the container name; the run line carries the seat arguments | `TestWiringTheLauncherLoadsTheBusLibrariesAndKnowsTheFlags` |
| Seat take is called once, just before the container starts; the canonical list replaces the given one before tmux records the session; the chooser runs once, before the rewrite; the launcher keeps no chooser logic of its own | `TestWiringSeatTakeRunsJustBeforeTheContainerAndAfterTheChooser` |
| The chooser is asked for a bare `--teams` and a team alone (also among seats), never for a list naming every seat; with nobody to ask a team alone still asks and a bare `--teams` does not; a restore, a restart, headless and no terminal count as nobody; the summary names each seat through ccy-teams; the one function for the flag and Quick Launch | `TestWiringTheChooserIsAskedForABareTeamsAndATeamAlone` |
| CCY_SEATS is set in two places only, the seats are taken once with it, after the Quick Launch's team launch | `TestWiringEveryRouteThatTakesASeatEndsInTheOneTake` |
| The cleanup ignores SIGHUP and SIGINT first, tells what ended without a goodbye last, then puts them back, and runs at every exit and before a restart's exec | `TestWiringCleanupTellsWhatEndedWithoutAGoodbyeAndRunsAtEveryExit` |

Not ported: the two cases of the wiring section that check fedora-desktop's own pin (that its
`ccy_libs` names each bus lib) and play (that it installs the pin's libs). Both belong to that
repository's pin and play, which the ccy repository does not hold; they stay with the play's own tests
there.

MISSING rows left in this layer: none. With this layer test-ccy-teams is ported in full.
