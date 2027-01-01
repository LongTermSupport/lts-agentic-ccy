# ccy-git-without-hardening

**Blocks:** a `git` command in the bash ccy ships (`files/`) without both
`-c core.fsmonitor=false` and `-c core.hooksPath=/dev/null`.

**Hazard:** a checkout's git config can name programs git runs. The launcher runs git on a
checkout a container session can write.

**Instead:** `git -c core.fsmonitor=false -c core.hooksPath=/dev/null ...`.

The rule is `qa/ast-grep/rules/ccy-git-without-hardening.yml`.
