# QA

The Go gate is `go -C qa tool go-qa --root .. run --no-fix` (go-qa-ci, configured by
`qa/go-qa.toml`). CI runs the same gate through go-qa-ci's reusable workflows.

## bash-limits

Tooling is Go: a bash file stays within the limits CLAUDE.md names (60 code lines, 90
statements, 4 functions, no associative arrays, no interactive UI, no data parsing past one `jq`
call). The measure is defined in the package doc of `qa/bashlimits`; the command is
`qa/cmd/qa-bash-limits`, to be run by a `bash-limits` stage of `qa/go-qa.toml` (written, not yet
wired: Plan 00001 Task 1.4 says why). The ratchet allowlist
`qa/bash-limits.allowlist` is empty: a file over the limits is ported to Go, never listed. The gate
compares the allowlist with its copy at the merge base and fails on any entry added.

## qa-trees-drift

`qa/trees.tsv` is the one table of the trees no QA gate opens (daemon-deployed files, `.git`,
`untracked/`). Every bash file it excludes is one bash-limits does not judge
(`TestEveryBashFileTheTreesTableExcludesIsUnjudged`), so the two lists cannot drift apart. Add a
tree to the table and to `qa/bashlimits/exempt.go` together.

## assignment-masks-substitution-failure

`local x="$(cmd)"` and `export x="$(cmd)"` take the exit status of `local` or `export`, so a
failing `cmd` is lost. Give each command substitution a plain assignment of its own
(`x="$(cmd)"`), then `local x` or `export x` on the next line. bash-limits reports it as a defect
rule, not a limit.
