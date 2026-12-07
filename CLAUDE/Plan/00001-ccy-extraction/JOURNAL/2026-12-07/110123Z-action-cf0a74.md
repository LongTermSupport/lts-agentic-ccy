## 11:01 · action · —

Task 1.4 built: the 22 ccy project rules with their analysistest proofs, the driver, and the bash-limits gate.

The 22 analyzers are the rows of fedora-desktop Plan 00270's rule-scopes.tsv with scope ccy. Each was copied with its fixtures from fedora-desktop, where it was proven red on its defect before its fix, and each passes its analysistest here (qa/rules, `go test ./rules/`). The shared helpers they use are one file, qa/rules/helpers.go, and the shapes project_seat_number_text judges are qa/seattext. qa/driver registers them for go-qa's [analyzers] stage, and `go-qa rules` lists all 22 with their pages.

The task named ccyversionbase, lxcattach and nokill as rules. They are commands over fedora-desktop's tree (they read its scripts and CCY_VERSION), not analyzers, so they travel with the import in Task 2.1 and are not built here.

bash-limits: qa/bashlimits and qa/cmd/qa-bash-limits with their plumbing (internal/proc, qatrees, cmdmain, cmdmaintest, stdinread, testchild), copied per Q3. The allowlist is qa/bash-limits.allowlist and is empty. One change from the original, test first: a base that has no allowlist yet passes when the list is empty (the commit that introduces the file), and still fails when the list holds an entry. Without it the first pull request could never pass against main.

Tasks 1.2 and 1.3 are ticked with the evidence in PLAN.md: main holds the reusable workflows and branch protection requires the eight new check names. actions-qa check --online needs a token and was not run.
