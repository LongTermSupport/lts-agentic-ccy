# ccy-unattended-refusal-status

**Blocks:** an `exit` or failing `return` on a path taken because nobody attends the launch or
after `ccy_prompt_refuse` or `ccy_restart_refuse`, and a `ccy_prompt_refuse` whose next command is
not `ccy_unattended_stop`.

**Hazard:** the pane's trampoline keeps a session's restore record for the status
`ccy_unattended_stop` ends with. A launch that ends another way can have its record deleted, and
the next restore does not start it.

**Instead:** `ccy_unattended_stop <reason> <sentence>` (`lib/unattended-stop.bash`).

The rule is `qa/ast-grep/rules/ccy-unattended-refusal-status.yml`.
