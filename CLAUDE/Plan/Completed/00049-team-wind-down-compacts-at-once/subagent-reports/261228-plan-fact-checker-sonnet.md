# Fact check: Plan 00049, Task 3.1

## Refuted

**3. The help's "default No" is held by `TestTheQuestionDefaultsToNo`.**

The test (`internal/teams/winddown/winddown_test.go:298`) answers the question with `|EXIT`, which
the fake resolves to the last row (`internal/teams/teamtest/console.go:187-188`). It asserts the
"Nothing was wound down." message, that nothing was typed, the question text, that a
"Yes, compact 1 session" row exists, and the heading. It asserts neither the row order nor the
preselected row, so nothing in it depends on the `false` default passed at
`internal/teams/winddown/winddown.go:303`. The test of the same name in
`internal/teams/shutdown/shutdown_test.go:269` covers shutdown, not wind-down.

Effect on the plan: "default No" is not shown to be held. Task 3.1 needs a test that fails when the
default becomes Yes, or the sentence must say only that an exit types nothing.

## Claims

| No. | Claim                                                                                                           | Verdict  | Evidence                                                                                                                                                                                                       |
| --- | --------------------------------------------------------------------------------------------------------------- | -------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| 1   | "The source is `winddown.Summary`"                                                                              | VERIFIED | `winddown.go:148` defines it, `winddown.go:155` puts it in the help, `internal/teams/app.go:97-98` puts it into the `{{wind-down}}` placeholder at `usage.txt:214`.                                            |
| 2   | "`TestTheUsageTextsWindDownIsTheCommandsOwnSummary` was red with the old hand-written entry, run `52247257032`" | VERIFIED | `gh run view`: conclusion `failure`, head `692fb545a`; the failed log names this test on both runners. At that commit `usage.txt` has no `{{wind-down}}` placeholder. Test at `internal/teams/app_test.go:77`. |
| 3   | "The help's "default No" ... [is] held by `TestTheQuestionDefaultsToNo`"                                        | REFUTED  | See above.                                                                                                                                                                                                     |
| 4   | "with no terminal, --yes is required" is held by `TestNoTerminalNeedsYes`                                       | VERIFIED | `winddown_test.go:327-336`: without `--yes` and without a terminal it expects the usage exit, the `--yes` message and nothing typed. The help states it at `winddown.go:174`.                                  |

The task's opening sentence ("no check ties ...") is unchanged wording apart from the checkbox, so it
was not counted. It reads in the present tense, and a check now ties the two.
