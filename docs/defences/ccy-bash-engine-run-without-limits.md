# ccy-bash-engine-run-without-limits

Every engine `run` in ccy's bash passes `"${CCY_LIMIT_ARGS[@]}"`, the limit set
`ccy_container_limits` fills (`lib/container-limits.bash`), so no container ccy starts is
outside the session's cgroup parent, process limit and memory cap.
