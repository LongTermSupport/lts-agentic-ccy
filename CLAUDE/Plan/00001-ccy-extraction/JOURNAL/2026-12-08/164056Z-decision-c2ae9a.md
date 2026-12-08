## 16:40 · decision · — — v1 Python-oracle tests deleted

The v1 tests that execute fedora-desktop's Python oracles (its `helpers/` tree, which this
repository does not carry) are deleted, on the D5 route of fedora-desktop Plan 00270 (its journal
entry 181229Z-decision-45b4e9): this repository carries the v1 group dormant and Plan 00282 (v1 bus
removal) removes it whole, so neither the oracles nor golden fixtures replacing them are brought in.
Deleted whole: `internal/bus/declare/parity_test.go` (its one stdlib-only check,
TestOtherDigitsAreIsdigitLessIsdecimal, kept as `digits_test.go`) with
`internal/bus/declare/testdata/parity/`, `internal/bus/seat/parity_test.go`,
`internal/pingbus/statusline/bounds_test.go`, `internal/pingbus/statusline/writers_test.go` with
`testdata/write_formats.py` and `testdata/palette.py`, and
`internal/teams/membership/testdata/read_membership.py`. Deleted from files that keep their Go-only
tests: TestTheRootRefusalIsMembersPys (`internal/bus/declare/lxc_test.go`); the TestReal tests that
run declare.py (`internal/declare/integration_test.go`, `internal/declare/lxc_test.go`);
TestThePaletteAndAutoColourAreThePythons (`internal/pingbus/statusline/colour_test.go`);
TestTheGrammarIsPingbusOwn, TestPingbusReadsTheCasesTheSameWay and TestTheFileContractIsPingbusOwn
(`internal/teams/membership`, the last one's Go-only isCheckout check kept as its own test); and the
four realDeclare tests of `internal/teams/lxcadd/declared_test.go`. The v1 parity is no longer
tested in ccy. To reverse: restore these files from the import commit 266d423, together with the
`helpers/` tree of the infrastructure repository's source commit
d7c487b7011d6493f1e593d44e302c006373a2cb.
