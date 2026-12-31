# ccy-bash-engine-run-without-limits

**Blocks:** an engine `run` or `create` in ccy's bash that does not pass `"${CCY_LIMIT_ARGS[@]}"`.

**Hazard:** a container made without the set is not given the session's cgroup parent, process
limit and memory cap.

**Instead:** pass `"${CCY_LIMIT_ARGS[@]}"`, which `ccy_container_limits` fills
(`lib/container-limits.bash`), among the command's options.

The check is the gate stage of the same name, which runs the test in `qa/enginerun`.
