# Fact check: rows 2.19 and 2.21 of PLAN.md

Scope: the claims the diff changes in task rows 2.19 and 2.21. Checked against the tree and git
log by reading. No Go command was run.

## Refuted

None.

## All claims

| #   | Claim                                                                                                                                                   | Verdict           | Evidence                                                                                                                                                                 |
| --- | ------------------------------------------------------------------------------------------------------------------------------------------------------- | ----------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| 1   | "Red first: CI 52298160215, both architectures."                                                                                                        | UNVERIFIABLE-HERE | The CI run record would settle it. In the tree, the fixture `f8efcc0bd` precedes the fix `237edbb84`                                                                     |
| 2   | "The cases never red before (2.13's `<a name>`, 2.15, 2.16, 2.17's HTML link, 2.20, and the guards of 2.10 and of the indented and quoted code blocks)" | VERIFIED          | Test diffs from `e2919f64b` to `237edbb84`: the cases added that passed on the code they met are these and no others                                                     |
| 3   | "each of the twelve plants" (one for each listed case)                                                                                                  | VERIFIED          | Plants 1 to 12 are in git log. By reading: `<a name>` (1), indented guards (2, 3), quoted guard (4), 2.15 (5), 2.16 (6 to 9), 2.20 (10), HTML link (11), 2.10 guard (12) |
| 4   | "each went red under a planted fault, on both architectures, on its own test"                                                                           | UNVERIFIABLE-HERE | The CI logs would settle it. By reading, each plant breaks the case it is paired with in claim 3, and no other unit case of these two packages                           |
| 5   | "is reverted to the same tree"                                                                                                                          | VERIFIED          | `git log --format='%h tree=%t parent=%p'`: all twelve reverts have tree `8496cb846`, the tree of `237edbb84`, the parent of plant 1                                      |
| 6   | "(CI 52298252882, ... 52305815143)"                                                                                                                     | UNVERIFIABLE-HERE | The CI run records would settle it. Twelve run numbers are listed for twelve plants                                                                                      |

## Limits of claim 2 and claim 4

None of these changes a verdict.

- Claim 2 is read as covering the cases of the section it sits in (tasks 2.9 to 2.21), not the
  unit tests task 2.7 added together with its code.
- The case "an HTML link is not judged" holds an `href` and a `src`
  (`qa/doclinks/doclinks_test.go:94`). Plant 11 judges `href` alone, so the case went red, but
  its `src` half has not been shown to.
- `TestALinkThroughASymlinkOrASubmodule` also asserts two refusals (`link/gone.md`,
  `real/x.md/z`). They are assertions inside a test that was red first, not cases of their own,
  and no plant aims at them.
