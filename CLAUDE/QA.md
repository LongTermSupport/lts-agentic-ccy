# QA

The Go gate is `go -C qa tool go-qa --root .. run --no-fix` (go-qa-ci, configured by
`qa/go-qa.toml`). CI runs the same gate through go-qa-ci's reusable workflows.

A local gate that fails a detector runs no `runners` stage. Before work is pushed, run the tests
as well: `go test ./...`, `go -C qa test ./...` and `go test -tags ccyteamstest ./internal/teams/...`,
never only the changed package, since a class guard judges files outside its own.

## bash-limits

Tooling is Go: a bash file stays within the limits CLAUDE.md names (60 code lines, 90
statements, 4 functions, no associative arrays, no interactive UI, no data parsing past one `jq`
call). The measure is defined in the package doc of `qa/bashlimits`; the command is
`qa/cmd/qa-bash-limits`, to be run by a `bash-limits` stage of `qa/go-qa.toml` (written, not yet
wired: Plan 00001 Task 1.4 says why). The ratchet allowlist
`qa/bash-limits.allowlist` is empty: a file over the limits is ported to Go, never listed. The gate
compares the allowlist with its copy at the merge base and fails on any entry added.

## bash-tests

The `bash-tests` stage (`runners` phase, `qa/go-qa.toml`) runs every `scripts/test-*.bash` and
fails on the first that exits non-zero. These are the bash tests of the launcher and its libraries
that came from fedora-desktop (Plan 00001, HANDOVER.md). A test is imported only when it is within
the bash-limits above; one that is over them is ported to Go as a test of its own, proven against
its bash original, and its bash copy is then not imported at all.

## test-tools

The `test-tools` stage (`detectors` phase) fails when a program the tests run is not on PATH, and
names every missing one. It checks only what CI installs for the tests; a program CI always has
(`git`, `bash`) is not listed.

## qa-tests

The `qa-tests` stage (`runners` phase) runs `go -C qa test ./...` uncached. The `test` step runs
these tests too, but answers a local run from Go's test cache, which does not watch the files
outside `qa/` that some of them judge.

## ast-grep

The `ast-grep` step runs the rules `sgconfig.yml` names, in `qa/ast-grep/rules`, each proven by a
case in `qa/ast-grep/tests`. They hold what the Go analyzers cannot read; each rule's file says
what it judges.

## doc-links

The `doc-links` stage (`detectors` phase, `qa/go-qa.toml`) runs `qa/cmd/qa-doc-links` (rule in
the package doc of `qa/doclinks`): in tracked markdown a relative link names a tracked file or
directory, and a `#anchor` names a heading there. It is marked `docs_only`, so a CI run of a
change to documentation alone runs it too. To fix a finding, point the link at where the target
is now, or drop the sentence. The directories its `-skip` entries exempt, each with its reason, are
in the stage; a new entry is the owner's decision.

It also reports an unquoted code fence that is never closed, a `-skip` that covers no markdown
file, and a link whose first segment reads as a scheme and is not `scheme://`, `mailto:` or
`tel:` (write `./` before a path).

What it does not do: a link in an indented code block inside a list is judged, since an indented
line there is taken for the item's text. Some code blocks and underlined headings, mostly at the
edges of quotes and lists, are not read as a reader sees them (Plan 00001 Task 2.23). An anchor
behind a symlinked directory or in a submodule is not judged.

## command-class

The `command-class` stage (`detectors` phase, `qa/go-qa.toml`) runs `qa/cmd/qa-command-class`
(rule in the package doc of `qa/commandclass`). Every command the Dockerfile installs onto PATH
(a COPY, `install`, redirect, link or `tar -C` into `/usr/local/bin`, `/usr/bin` or `/bin`, a
literal `for` loop expanded, and the commands of each `npm install -g` package) needs a row in
`qa/command-classes.tsv` declaring it HUMAN, MACHINE or BOTH, and a MACHINE command is named
`_<family>-<name>` unless its row's exempt column says why not. The commands of an npm package are
declared first in `qa/command-classes-npm.tsv`, which npm's bin map cannot supply on CI. A
runtime column names the file that links a command when the image runs; the stage checks that
file holds the path.

To fix a finding, edit the row the finding names: add the row for a new command, remove or rename
the row of a command the Dockerfile no longer installs, or rename a MACHINE command to
`_<family>-<name>` with its callers. An exemption is the owner's decision, with its reason in the
row. The stage does not read `pip` or `pipx` installs.

A global npm install lists its packages literally: a word holding a shell variable is refused,
except a whole double-quoted `"name@${VAR}"` or `"name@$VAR"` (scoped or not) whose name is
literal. The stage does not check the variable's value, so the version could be a URL, an `npm:`
alias or a git source. Pin the build argument where it is set (an `ARG` default or a pinned step),
so a reader of the Dockerfile still sees the version.

## qa-trees-drift

`qa/trees.tsv` is the one table of the trees no QA gate opens (daemon-deployed files, `.git`,
`untracked/`). Every bash file it excludes is one bash-limits does not judge
(`TestEveryBashFileTheTreesTableExcludesIsUnjudged`), so the two lists cannot drift apart. Add a
tree to the table and to `qa/bashlimits/exempt.go` together.

Every entry of the bash-limits exemption tables names files this repository tracks
(`TestEveryShippedExemptionMatchesATrackedFile`): an entry that matches nothing exempts whatever
is added there later, so it is deleted, and added back when the files arrive. The ratchet
allowlist starts empty and stays empty unless the owner decides otherwise: an empty list against a
base that has none passes, a list with an entry against such a base fails, and any entry added
after that fails against the merge base.

The daemon-owned single files (`CLAUDE/Plan/mkplan.bash`, `.claude/init.sh`,
`.claude/provision.sh`) count as exempt only while a hooks-daemon upgrade commit in the history
names them in its `UPGRADE_METADATA` `modified_files=` list. Upgrade commits name `mkplan.bash` and
`provision.sh`; none names `init.sh`. The stage is not on `main`: it reports `init.sh` and the bash
files over the limits (Plan 00001 Task 1.4).

## assignment-masks-substitution-failure

`local x="$(cmd)"` and `export x="$(cmd)"` take the exit status of `local` or `export`, so a
failing `cmd` is lost. Give each command substitution a plain assignment of its own
(`x="$(cmd)"`), then `local x` or `export x` on the next line. bash-limits reports it as a defect
rule, not a limit.
