# Fact check: Plan 00048 diff and Plan 00027 Task 4.4.16

## Refuted claims

None.

## Claims

| #   | Quoted claim                                                                                                                 | Verdict  | Evidence                                                                                                                                                                                                                                  |
| --- | ---------------------------------------------------------------------------------------------------------------------------- | -------- | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| 1   | "**Status**: Complete" (00048)                                                                                               | VERIFIED | Every task and the success criterion in `CLAUDE/Plan/Completed/00048-seat-role-on-session-cards/PLAN.md:43-58` is ticked; the folder is under `Completed/`; `CLAUDE/Plan/README.md:53` lists it as Complete.                              |
| 2   | "delivered in 915c90673" / "Delivered in merge `915c90673`"                                                                  | VERIFIED | `915c90673` has two parents, is an ancestor of `origin/main`, and its diff against the first parent changes `internal/sessions/seats.go` and adds `internal/sessions/seatrole_test.go`.                                                   |
| 3   | "ccy 0.1.99"                                                                                                                 | VERIFIED | `CCY_VERSION` is `0.1.98` at `915c90673^1` and `0.1.99` at `915c90673` (`files/var/local/claude-yolo/claude-yolo:16`); that commit's `docs/ccy-changelog.md:20` heads the 0.1.99 entry.                                                   |
| 4   | "the wrapper marks ... the pane of a claude that ran and ended in error like a failed start's (`lib/session-registry.bash`)" | VERIFIED | `files/var/local/claude-yolo/lib/session-registry.bash:605`: any non-zero status other than 88 runs the same step that sets `@ccy-ended` (line 604), with no test of whether claude ran.                                                  |
| 5   | "the wrapper ... words the pane ... like a failed start's"                                                                   | VERIFIED | Same line: `<prefix> exited with status <rc>. Press Enter to close this session.` for every such status. Only status 88 (unattended stop) is worded differently. The Go twin ends on the same words (`internal/registry/restore.go:635`). |
| 6   | "the verdict goes by the last line (`restore.Judge`)"                                                                        | VERIFIED | `internal/restore/verdict.go:138-143`: for a live session the last non-blank line ending in `screen.EndedText` gives an ended verdict before any other reading of the screen.                                                             |

## Note on Task 4.4.16 (not a refutation)

No `TestAHeldPaneWithClaudesScreenAboveReadsAsEnded` exists in the tree, as expected for an open
task. By `verdict.go:138-143`, a `restore.Judge` fixture with an input box above the ended line
would already be judged ended, so it would pass when first written. Task 4.4 says each task below
starts with a fixture seen red; a red run would need a plant, or a reader other than
`restore.Judge`.
