# ccy-bash-tmux-name-field

**Blocks:** a tmux format in the repository's shell whose session name cannot be told from the
fields beside it: the only safe forms are the name alone as the whole format, and the name
followed by `:`. No other field is known to hold no space.

**Hazard:** a session name may hold a space and most other characters, so a line split at one of
those is split inside the name. A session a person named with a space then broke the listing.

**Instead:** write `#{session_name}:#{...}` and read the line with `IFS=':'`. tmux replaces `:` in
a name with `_`, so it ends the field exactly.

**Not caught:** a format assembled from parts, with the name and the next character in different
strings.

The rule is `qa/ast-grep/rules/ccy-bash-tmux-name-field.yml`; the Go code's is the analyzer
`project_tmux_name_field`.
