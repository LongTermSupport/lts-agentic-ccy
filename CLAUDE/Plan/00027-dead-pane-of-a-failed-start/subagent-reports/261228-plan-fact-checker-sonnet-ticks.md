# Fact check: PLAN.md Tasks 4.4.10 and 4.4.15, added or changed claims

## Refuted claims

None.

## Claims

| #   | Claim                                                                                                | Verdict  | Evidence                                                                                                                                                                                                                                                     |
| --- | ---------------------------------------------------------------------------------------------------- | -------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| 1   | Task 4.4.10 is done (ticked)                                                                         | VERIFIED | The one item the diff adds to it, the start offer's red and green runs, holds (claims 2 and 3). `addDesired` is carried by the open Task 4.4.15 (`PLAN.md:144-153`). The earlier "Done" claims of the task are unchanged by the diff and were not rechecked. |
| 2   | The start offer counting no held session as holding a seat was "red in run `52240080849`"            | VERIFIED | Conclusion `failure` at `e0d735cb1` (adds only `picker/held_test.go`). The failed log shows `TestASeatOnlyAHeldSessionNamesDoesNotStopTheStartOffer` failing at `held_test.go:51` on both architectures.                                                     |
| 3   | "green in run `52240558791`"                                                                         | VERIFIED | Conclusion `success` at `cbad1cbef`, which has `e0d735cb1` as an ancestor and changes `board/snapshot.go`.                                                                                                                                                   |
| 4   | `TestAHeldSessionsMembershipStillTakesTheSeatFromARunningOne` is "red by plant in run `52241347924`" | VERIFIED | Conclusion `failure` at `0b7c8bebd`, a one-line plant in `discover/discover.go` (a record's session keeps its seat over a membership). The failed log shows this test failing on both architectures. The test is at `board/heldseat_test.go:13`.             |
| 5   | `TestATakeDownLeavesARunningSessionWhoseSeatAHeldMembershipNames` is red in the same run             | VERIFIED | Same log, both architectures. The test is at `shutdown/heldseat_test.go:12`.                                                                                                                                                                                 |
| 6   | `TestAWindDownGoesToTheHeldNameOnARunningSessionsSeat` is red in the same run                        | VERIFIED | Same log, both architectures. The test is at `winddown/heldseat_test.go:14`.                                                                                                                                                                                 |

The same planted run also fails `TestDesiredFilesNameSeatsTooAndARecordWins`, which the plan does not
name and does not need to.

Totals: 6 claims, 6 verified, 0 refuted, 0 unverifiable.
