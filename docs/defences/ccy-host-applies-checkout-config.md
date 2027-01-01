# ccy-host-applies-checkout-config

**Blocks:** host bash that names `.claude/ccy/mounts` or a checkout's `.last-launch.conf`, that
starts a compose `up`, `run` or `create` with no `ccy-teams internal checkout-pin compose` before it
in the same function, or that calls `load_project_mounts` without stopping when it fails.

**Hazard:** a session can write its checkout. The host applies what a checkout asks for only once a
person has approved that content.

**Instead:** read the mounts with `ccy-teams internal project-mounts`, the saved launch choices
with the launcher's `--read-launch-config`, `--write-launch-config` or `--launch-network`, and ask
`ccy-teams internal checkout-pin compose` before a compose start.

**Also blocks:** a `git` command in the bash ccy ships (`files/`) without both
`-c core.fsmonitor=false` and `-c core.hooksPath=/dev/null` before its subcommand; and, for any
subcommand but `rev-parse`, `config`, `remote` and `--version`, one that does not pin the
repository with `--git-dir`, `--work-tree` (or `GIT_DIR=`, `GIT_WORK_TREE=`) and
`GIT_COMMON_DIR=`; those four too once they name any part of the repository; and one that sets
either key with `--config-env`. A checkout's git config can name programs git runs, and can move git to
another directory.

**Instead:**
`GIT_COMMON_DIR="$PWD/.git/." git --git-dir="$PWD/.git/." --work-tree="$PWD" -c core.fsmonitor=false -c core.hooksPath=/dev/null ...`.

The check is the gate stage of the same name, which runs the tests in `qa/hostconfig`.
