# Fact check: Plan 00045, first success criterion

Scope: only the claims the diff adds or changes (the ticked first success criterion).
7 claims: 4 verified, 0 refuted, 3 unverifiable here.

## Refuted claims

None.

## Weakness to settle: what run `52259719075` covers

This is not a refutation, because the run's event and log were not read.

- `.github/workflows/ci.yml:22-28` says a code change runs go-qa's diff mode (the changed packages
  and their importers). The full suite runs only on the triggers listed there.
- `2cb7c2ce5` differs from its first parent `b7439ff15` in three plan documents and one test file,
  `internal/restore/verdict_test.go` (`git diff --stat b7439ff15 2cb7c2ce5`).
- So unless that run was a full one, its passing `analyzers` stage does not show that the rule
  reports nothing over the whole repository.
- To settle it: the run's log showing full mode, or a citation of a full run (manual, scheduled or
  release) on a commit that registers the rule.

## Claims

| #   | Claim                                                   | Verdict           | Evidence                                                                                                                                                                                                                                                             |
| --- | ------------------------------------------------------- | ----------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| 1   | "The rule is blocking"                                  | VERIFIED          | `qa/rules/table.go:51` registers it in `All()`; `qa/driver/main.go:17-22` passes `All()` to the driver; `qa/go-qa.toml:12-14` names that driver; `.github/workflows/ci.yml:48-52` runs go-qa. Branch protection itself was not read.                                 |
| 2   | "and reports nothing"                                   | UNVERIFIABLE-HERE | No go command was run and no run log was read. See the section above.                                                                                                                                                                                                |
| 3   | "with no exemption"                                     | VERIFIED          | `qa/record.toml` has comments only; `git grep` for the rules' names over Go, TOML, YAML, allowlist and TSV files finds only `qa/rules/table.go:51`; no allowance is passed there or in the driver; `qa/go-qa.toml:20-21` turns the record and suppression checks on. |
| 4   | "`qa/rules/table.go:51`" (where the rule is registered) | VERIFIED          | `kitrules.ExitAnswer` is on line 51 now, and also at `b0f35bc0a`.                                                                                                                                                                                                    |
| 5   | "Red at 22 places before the fixes (run `51815411537`"  | UNVERIFIABLE-HERE | The only other record is this plan's journal entry `JOURNAL/2026-12-28/085836Z-finding-30ef23.md:5-7`. Consistent with it: `b0f35bc0a` registers the rule with go-qa-ci v0.14.0 (`qa/go.mod:11` at that commit). Settled by the run's log.                           |
| 6   | "passing on `2cb7c2ce5` (run `52259719075`)"            | UNVERIFIABLE-HERE | The commit exists. The run's result is recorded only in the same journal entry (line 8). Settled by the run's commit, conclusion and mode.                                                                                                                           |
| 7   | "`qa/record.toml` holds no exception"                   | VERIFIED          | `qa/record.toml:1-3` is the whole file: three comment lines, no entry.                                                                                                                                                                                               |
