# ccy-bash-wait-on-last-background-status

**Blocks:** `wait "$!"` in the repository's shell, and `$!` saved straight after a process
substitution to wait on later.

**Hazard:** bash keeps the status of a process substitution only until another child takes its
place. Under load, `wait "$!"` after one can fail although the reader succeeded, and the launch or
restart is refused (issues 24, 25).

**Instead:** capture the output first and check the command's own status. Output that is NUL
separated cannot be held in a variable: its reader carries its status in the stream
(`files/var/local/claude-yolo/lib/reader-status.bash`). A job started with `&` waits on its saved
pid, which is not this class.

**Not caught:** `$!` saved after another command has come between it and the process substitution.

**Caught though not the class:** the saved pid of a `&` job whose own command holds a process
substitution.

The rule is `qa/ast-grep/rules/ccy-bash-wait-on-last-background-status.yml`.
