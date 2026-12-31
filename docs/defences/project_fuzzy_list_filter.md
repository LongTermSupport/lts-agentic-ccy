# project_fuzzy_list_filter

**Blocks:** a `ui.Picker` literal whose `Runner` is not `listfilter.Literal(...)`, and fzf run
directly (`execx.Cmd` or `os/exec` naming `fzf` or `fzf-tmux`).

**Hazard and the shell's form of it:** [ccy-bash-fuzzy-list-filter](ccy-bash-fuzzy-list-filter.md).

**Instead:** `&ui.Picker{Runner: listfilter.Literal(runner), ...}`.

**Not caught:** a Picker built by `new`, a `Runner` set after the literal, and fzf named by a
value that is not a constant.
