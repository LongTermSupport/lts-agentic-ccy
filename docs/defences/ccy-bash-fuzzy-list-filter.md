# ccy-bash-fuzzy-list-filter

**Blocks:** an `fzf` command in the repository's shell without both `--exact` and `--ignore-case`.

**Hazard:** fzf matches fuzzily unless told otherwise, so a typed word lists every row that has
its letters somewhere in order, and the filter does not narrow the list to what was asked for.

**Instead:** `fzf --exact --ignore-case ...`.

**Not caught:** fzf run through a variable, a wrapper or a command string, and options it takes
from its environment.

The rule is `qa/ast-grep/rules/ccy-bash-fuzzy-list-filter.yml`; the Go code's is the analyzer
`project_fuzzy_list_filter`.
