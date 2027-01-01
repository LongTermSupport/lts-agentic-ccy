# ccy-git-without-hardening

**Blocks:** a `git` command in the bash ccy ships (`files/`) without both
`-c core.fsmonitor=false` and `-c core.hooksPath=/dev/null` before its subcommand; and, for any
subcommand but `rev-parse`, `config`, `remote` and `--version`, one that does not pin the
repository with `--git-dir`, `--work-tree` (or `GIT_DIR=`, `GIT_WORK_TREE=`) and
`GIT_COMMON_DIR=`.

**Hazard:** a checkout's git config can name programs git runs, and can move git to another
directory. The launcher runs git on a checkout a container session can write.

**Instead:**
`GIT_COMMON_DIR="$PWD/.git/." git --git-dir="$PWD/.git/." --work-tree="$PWD" -c core.fsmonitor=false -c core.hooksPath=/dev/null ...`.

The rule is `qa/ast-grep/rules/ccy-git-without-hardening.yml`.
