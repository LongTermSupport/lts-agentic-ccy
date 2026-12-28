## 17:30 · finding · — — what the bash-limits stage reports

Tasks 2.18 and 2.22 landed: `main` is `b0a2d75e565d11cec9e917f2d3d9da8b8d5524a5`, CI 52344213845
and Public safety 52344213774 green on the push. `ci/doc-links-rest` (`4de9ba32e4ec`) and
`ci/land-doc-links-rest` (`b0a2d75e565d`), both merged and held by `main`, are removed, local and
remote.

The `project-bash-limits` stage ran on `ci/bash-limits-stage`: CI 52346847878 (`cb09fbc94`)
failed on it alone, 18 findings.

- `.claude/init.sh`: daemon-owned, no upgrade commit names it.
- Over the limits: `.semgrep/lxc-attach-streams.bash`; `files/var/local/claude-code/cc` and
  `cc-teams.bash`; under `files/var/local/claude-yolo/`, `claude-yolo`,
  `agent-browser-session-guard`, `entrypoint.sh` and, in `lib/`, `common-pure`, `common`,
  `docker-health`, `dockerfile-custom`, `network-management`, `restart-request`,
  `session-lifecycle`, `session-registry`, `ssh-handling`, `tmux-session`, `token-management`.

The stage stays off `main`: the allowlist gains no entry without the repository owner's decision.
The branch is kept as the evidence.
