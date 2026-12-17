# Independent review of commit 5acccaf5e (issue 212)

A fresh reviewer read the diff without the author's conclusions. Its findings, and what was done
with each, in the commit after the review.

| #   | Finding                                                                                                                                           | Outcome                                                                                                                    |
| --- | ------------------------------------------------------------------------------------------------------------------------------------------------- | -------------------------------------------------------------------------------------------------------------------------- |
| 1   | The five fixes treated a plain file above a path (ENOTDIR) as an error; the repository counts it as absent (`hostdirs.go`, `registry/restore.go`) | Fixed: `fsx.Absent` at the CI image choice, the daemon directory and the ssh key lookup; a test pins the CI image choice   |
| 2   | The rule's window ended at the first assignment in source order, so a stat in each branch of an if/else with the error returned after was flagged | Fixed: only a later assignment among the statements beside the call ends the window; fixture case `branchAssigned`         |
| 3   | A stat in a closure assigning an outer variable was judged against the closure alone                                                              | Fixed: a closure is judged with the function declaration around it; fixture cases `closureAssignsOuter`, `closureOwnError` |
| 4   | Missed forms: `var` bindings, `(*os.File).Stat`, `fs.StatFS`, `os.DirFS`, aliased `stat := os.Stat`                                               | Stated in the rule's page as not caught; none occurs in the repository                                                     |
| 5   | The ssh `exists` closure and the CI MCP-config branch had no test                                                                                 | Fixed: `regularFile` is a named function with its own test; `TestAnMCPConfigThatCannotBeLookedAtIsRefusedWithTheReason`    |
| 6   | The new tests fail on the old code                                                                                                                | Confirmed                                                                                                                  |
| 7   | `alerted` now errors on a directory at the mark path                                                                                              | Accepted: an unexpected thing at the mark is an error, loudly                                                              |
