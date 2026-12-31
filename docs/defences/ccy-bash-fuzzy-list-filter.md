# ccy-bash-fuzzy-list-filter

**Blocks:** an `fzf` or `fzf-tmux` command in the repository's shell, by name or path, also behind
`command`, `env`, `exec` or `nohup`, without both `--exact` and `--ignore-case` or with an option
that undoes either.

**Hazard:** fzf matches fuzzily unless told otherwise, so a typed word lists every row that has
its letters somewhere in order, and the filter does not narrow the list to what was asked for.

**Instead:** `fzf --exact --ignore-case ...`.

**Not caught:** fzf run through a variable, another wrapper or a command string, and options it
takes from its environment.

The rule is `qa/ast-grep/rules/ccy-bash-fuzzy-list-filter.yml`; the Go code's is the analyzer
[`project_fuzzy_list_filter`](project_fuzzy_list_filter.md).
