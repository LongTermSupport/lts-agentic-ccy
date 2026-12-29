# Plan 00001 fact check: task 2.8, the module sums of v0.16.0

Scope: only the sentence of `PLAN.md` (lines 176-177) that the checked diff adds or changes.

## Refuted claims

None.

## Claims

| No. | Quoted claim                                               | Verdict           | Evidence                                                                                                                                                 |
| --- | ---------------------------------------------------------- | ----------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------- |
| 1   | "The `qa/go.sum` lines of v0.16.0" (that such lines exist) | VERIFIED          | `qa/go.sum:1` (module hash) and `qa/go.sum:2` (`go.mod` hash) name `github.com/LongTermSupport/go-qa-ci v0.16.0`; `qa/go.mod:11` requires that version.  |
| 2   | "equal the module checksum database's (`sum.golang.org`)"  | UNVERIFIABLE-HERE | No file in this tree holds the database's record. A lookup of the module at v0.16.0 in `sum.golang.org`, compared with `qa/go.sum:1-2`, would settle it. |
| 3   | "CI is green on them"                                      | UNVERIFIABLE-HERE | A CI result is not in the tree. The run for a commit that carries these two lines would settle it.                                                       |
