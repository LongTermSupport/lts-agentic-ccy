# ccy-host-applies-checkout-config

**Blocks:** host bash that names `.claude/ccy/mounts` or a checkout's `.last-launch.conf`, or that
starts a compose `up`, `run` or `create` in a function with no `checkout-pin` line above it.

**Hazard:** a session can write its checkout. The host applies what a checkout asks for only once a
person has approved that content.

**Instead:** read the mounts with `ccy-teams internal project-mounts`, the saved launch choices
with the launcher's `--read-launch-config`, `--write-launch-config` or `--launch-network`, and ask
`ccy-teams internal checkout-pin compose` before a compose start.

The check is the gate stage of the same name, which runs the test in `qa/hostconfig`.
