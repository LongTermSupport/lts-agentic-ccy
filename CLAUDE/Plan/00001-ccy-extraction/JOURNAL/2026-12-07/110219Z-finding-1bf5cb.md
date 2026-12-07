## 11:02 · finding · —

The bash-limits stage is built but not wired, and Task 1.4 stays in progress.

Run over this repository with an empty allowlist the gate reports CLAUDE/Plan/mkplan.bash (1117 lines, far over the limits). The gate exempts a daemon-owned file only while a hooks-daemon upgrade commit names it in its UPGRADE_METADATA modified_files, and the install commit here (2978e0a) carries no such block, so the file is measured. Forging the proof is not an option, an allowlist entry contradicts the empty allowlist the task asks for, and a non-empty list cannot pass the first pull request anyway (the base, main, has no allowlist, and the gate accepts that only for an empty one). The stage is left commented in qa/go-qa.toml with the reason. It is wired once a daemon upgrade commit names the file, or the owner decides.
