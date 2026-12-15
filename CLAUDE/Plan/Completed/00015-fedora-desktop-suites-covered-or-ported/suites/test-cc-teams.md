# test-cc-teams: cc's agent team bus library

`scripts/test-cc-teams.bash` of fedora-desktop unit-tests `files/var/local/claude-code/cc-teams.bash`:
`cc --teams` and `cc --bus` put the desktop session in teams as a host member, and each property of
that library is one a later edit could quietly lose. The suite runs the real library with a stand-in
`ccy-teams` and `agent-bus`. Nothing in ccy tested this library before, so every row was MISSING and
each is a Go test in `internal/ccylaunch/ccteams_test.go`, which runs the real library through a
small driver script. The cc-run half (the settings, session line and prompt it writes) is tested
where it lives, in `internal/teams/teamchatlaunch`.

| Case | The ccy test that asserts it |
| --- | --- |
| `--teams <team>` is taken out; `--teams=<list>` takes several teams; no `--teams` keeps every argument; a bare `--teams` and `--teams=` are chooser launches; an option where the list belongs means it was left out | `TestCCTeamsTheArgumentsAreSplitAsCcyDoes` |
| `--bus` is the bus on no team; `--teams` alone is not `--bus`; `--teams` twice and `--bus` with `--teams` are refused 64 | same test |
| Plain cc asks the chooser which team the checkout holds a host seat of and joins it; with no seat it joins nothing; `--no-teams` asks nothing and joins nothing, claude never sees it; outside ccy's tmux it asks nothing; a failing chooser is cc's exit | `TestCCTeamsPlainCcJoinsTheOneTeamItsCheckoutHoldsAHostSeatOf` |
| Attended: the chooser's list is the seats, asked as host with the list as given, then the seat check, which checks what the chooser printed; nothing on stdout; a bare `--teams` passes an empty list; leaving the chooser ends cc quietly with 0 | `TestCCTeamsTheChooserIsAskedAsHostAndTheSeatCheckChecksTheList` |
| A declined consent or failed chooser is cc's exit; a chooser that refuses for want of a terminal (78) is cc's exit with agent-bus never called; agent-bus refusing the list is cc's exit; a full list still asks the chooser; the library has no attended or `--resolved` branch left | same test |
| `--bus` asks the chooser only the consent, with the list; makes no seat and checks none; a declined consent is cc's exit | `TestCCTeamsBusAsksOnlyTheConsentAndMakesNoSeat` |
| Take names every seat and the host type; the seats exist; the launch block is asked for them and shown on stderr, none on stdout; no sentence naming the handles is made | `TestCCTeamsTheSeatsAreTakenAsHostAndTheBlockIsShownOnStderr` |
| cc's settings file denies Read and Edit of every listed Matrix client's folders (Flatpak data, each native folder and its named profiles) and of the keyring, Bash the plain routes to the keyring and each client, and Edit of the acceptance record's folder; the client list names three clients | `TestCCTeamsTheDenyFileDeniesEveryMatrixClientsFoldersAndTheKeyring` |
| The library makes no `.claude/ccy/` itself; cc's header and the chooser name one acceptance record | `TestCCTeamsTheLibraryMakesNoDirectoryAndNamesTheConsentRecordTheChooserWrites` |
| Plain cc starts the same cc-claude, so both paths get the window; cc puts the kit first on PATH so the hook runs the kit's pingbus | `TestCCTeamsPlainCcStartsCcClaudeAndTeamsPutTheKitFirstOnPath` |
| Prepare runs the chooser, the seat check, the take and the block in that order; agent-bus saw check then take; the seat exists; the command is cc-run with the session, cc's pid, the seats and the claude arguments | `TestCCTeamsPrepareRunsTheChooserTheTakeTheBlockThenBuildsTheCommand` |
| A declined consent stops prepare (1) before any seat is taken and makes nothing in the checkout, not even `.claude/ccy/` | `TestCCTeamsADeclinedConsentStopsPrepareBeforeAnySeatOrDirectoryIsMade` |
| `--bus` prepare asks the consent, takes no seat | `TestCCTeamsBusPrepareAsksTheConsentAndTakesNoSeat` |

Not ported, because what they check is not in this repository: that the agent-bus plugin's text never
mentions the owner's Element session, and that its hooks file runs the session-start hook (both are
the v1 agent-bus kit, which fedora-desktop holds and Plan 00282 removes); that the play installs
`cc-claude` and the two library files (the play); and that pingbus's config names the same acceptance
record as the chooser (the pingbus half). Those stay with the kit, the play and pingbus in
fedora-desktop. The chooser's half of the record is the constants the last two library rows read.

MISSING rows left in this suite: none.
