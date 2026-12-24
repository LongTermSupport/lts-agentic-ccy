# Part 2 build report

Branch `ci/teams-v1-takedown-only`, from `ci/teams-remove-v1`, with `origin/main` merged in.
Option A as designed in PLAN.md, approved by the team's coordinator (not the owner). No test, vet
or build was run on the host (the edit hooks ran `go vet` on their own).

## After review

- A host_vars that changed between the two reads, or is a symbolic link, is refused.
- A replaced `state:` or `purge:` line keeps its comment; a value that already says so is left.
- A team already declared so writes no file and no backup, and `remove` says UNCHANGED.
- A missing host_vars is named; "the checkout has gone" is said only when the checkout has.
- The unreadable state and its arms are deleted: an unreadable entry fails the whole read.
- A FIFO stamp is never opened (`TestOverviewNeverOpensAStamp`, the issue 195 guard).
- Apply of a built team with no play is refused (`TestApplyOfABuiltTeamWithNoPlayIsRefused`).
  This one could not be red: part 1's play-file check already holds it.

Red seen in CI run 51587160285 (the fix reverted in `5bca6b4ee`, restored in `038c25a8d`): the
tests of the comment, the changed file, the symlink, the unchanged declaration (two) and the
missing host_vars (three) failed, and nothing else. The first red commits never ran their tests,
stopped by a `gosec` finding fixed in `5118a6b8e`. CI is green on `f5c69517a`.

## Removed tests

| Removed                                                      | Behaviour now held by                                                 |
| ------------------------------------------------------------ | --------------------------------------------------------------------- |
| `TestStatusSortsInstalledAndParsesRows`                      | `TestOverviewWorksOutEachTeamsStateFromTheDeclarationAndTheStamps`    |
| `TestStatusRejectsAShortLine`                                | tested the status run that is gone                                    |
| `TestDropLimitAndRemove`                                     | `TestDropLimit`, `TestRemoveEditsTheHostVarsKeepingABackupAndTheMode` |
| `TestOverviewIsTheDeclaredTeamsAndTheStatesOfOneStatusRun`   | `TestOverviewWorksOutEachTeamsStateFromTheDeclarationAndTheStamps`    |
| `TestOverviewRefusesAMalformedStatusLineOrAFileV1Refuses`    | `TestOverviewRefusesAFileV1Refuses` (no status line to malform)       |
| `TestAnUnchangedWorldReusesTheVerdict`                       | tested the cache that is gone                                         |
| `TestEachInputOfTheVerdictChangedRunsItAgain`                | tested the cache that is gone                                         |
| `TestAStampThatIsNotARegularFileIsNeverOpened`               | `TestOverviewNeverOpensAStamp`                                        |
| `TestADifferentSourceOrAppliedDirectoryRunsItAgain`          | tested the cache that is gone                                         |
| `TestAByteCompiledCacheIsNotAnInput`                         | tested the cache that is gone                                         |
| `TestAnEditKeepingSizeAndTimeIsNotSeen`                      | tested the cache that is gone                                         |
| `TestAFailedStatusRunIsNotKept`                              | tested the cache that is gone                                         |
| `TestAStatusAnswerThatDoesNotParseIsNotKept`                 | tested the cache that is gone                                         |
| `TestABridgesIPv4AddressesAreReadInProcess`                  | tested the cache that is gone (the bridge was only an input of it)    |
| `TestApplyAllBrokenRefuses`                                  | state deleted; `TestOverviewRefusesAFileV1Refuses`                    |
| `TestRemoveRefusesAnUnreadableEntry`                         | state deleted; `TestOverviewRefusesAFileV1Refuses`                    |
| `TestRemoveUnchangedDeclareLineIsPassedOn`                   | `TestRemoveOfATeamDeclaredAbsentAlreadySaysUnchanged`                 |
| `TestOpeningElementFromTheMenuStartsItApartAndKeepsTheBoard` | `TestOpeningElementStartsItApart` (the redraw after it is not held)   |
| `TestNewPasswordFromTheMenuAsksFirstAndDefaultsToNo`         | `TestANewPasswordAsksFirstAndDefaultsToNo`                            |
| `TestTheOverviewReadsTheHostVarsAndRunsOnlyStatus`           | `TestTheOverviewRunsNoProcess`                                        |

## Built

- v1 state worked out in Go from host_vars, applied stamps and homeserver units
  (`internal/declare/state.go`); `verdict.go` removed.
- `mark_absent` ported (`internal/bus/declare/edit.go`), with a backup of the host_vars.
- `host.NeedCheckout` keys on the host_vars file.
- The picker refuses a v1 team's Element, password and coordinator lines.
- `CCY_VERSION` 0.1.84, changelog, `usage.txt`.
- Red test first (`internal/teams/app_v1nofiles_test.go`), seen red in CI run 51576942929.

## Beyond the design

- An apply (dormant v1 path) accepts a team in the "built" state, else every apply reports it
  as not as declared.
- Picker tests of the refused v1 flows call the dormant flow directly, or expect the refusal.

## Part 1 failures (CI run 51576052212)

All were stale tests, not defects in part 1:

- `TestRemoveStillThereAfterThePlay`: expected the old wording "after the play".
- `TestRemoveOrParkCancelledRemoveEndsWith130` and
  `TestPickerNamesTheVerbWhenAFlowFailsAndStopsWhenItIsCancelled`: their rigs did not provide
  the installer that part 1 checks for before asking anything.

## Open

- Merge to `main` (signed merge commit), not done here.
- The dormant v1 code listed in PLAN.md is still the owner's decision.
- A zero-length host_vars is refused by the v2 reader ("not one YAML mapping"); seen from a test
  world, not changed.
