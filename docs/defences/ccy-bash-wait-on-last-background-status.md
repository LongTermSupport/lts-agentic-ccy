# ccy-bash-wait-on-last-background-status

**Blocks:** `wait "$!"` in the repository's shell.

**Hazard:** bash keeps the status of a process substitution only until another child takes its
place. Under load, `wait "$!"` after one can fail although the reader succeeded, and the launch or
restart is refused (issues 24, 25).

**Instead:** capture the output first and check the command's own status. Output that is NUL
separated cannot be held in a variable: its reader carries its status in the stream
(`files/var/local/claude-yolo/lib/reader-status.bash`). A background job waits on a saved pid.

The rule is `qa/ast-grep/rules/ccy-bash-wait-on-last-background-status.yml`.
