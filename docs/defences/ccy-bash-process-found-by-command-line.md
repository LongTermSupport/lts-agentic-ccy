# ccy-bash-process-found-by-command-line

**Blocks:** `pgrep -f` and `pkill -f` in the repository's shell.

**Hazard:** a command line is one spelling of a command. A container's session is reached by
`podman run`, by `podman start --attach` under the network policy, by `podman attach` or through a
wrapper. A pattern written for one reads a live session in another as absent, and ccy then offers
to stop it.

**Instead:** read the process table in Go, where each spelling is parsed (`internal/sessprobe`).
The launcher asks `claude-yolo --list-unattended`.

The rule is `qa/ast-grep/rules/ccy-bash-process-found-by-command-line.yml`.
