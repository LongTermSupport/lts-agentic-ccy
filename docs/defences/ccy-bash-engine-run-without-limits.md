# ccy-bash-engine-run-without-limits

**Blocks:** an engine `run` in ccy's bash that does not pass `"${CCY_LIMIT_ARGS[@]}"`.

**Hazard:** a container run without the set is not given the session's cgroup parent, process
limit and memory cap.

**Instead:** pass `"${CCY_LIMIT_ARGS[@]}"`, which `ccy_container_limits` fills
(`lib/container-limits.bash`), among the run's options.

The rule is `qa/ast-grep/rules/ccy-bash-engine-run-without-limits.yml`.
