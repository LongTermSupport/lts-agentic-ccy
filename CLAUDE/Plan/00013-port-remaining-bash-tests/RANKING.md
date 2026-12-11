# The order the remaining tests are ported in

Ranked by risk covered, then size, from each script's header and its line count in fedora-desktop.
The bodies were not read when the ranking was made; read each before porting it and correct this
file if the header misled. Sizes are bash lines.

## Already ported, whole or in part

A Go test here says "Ports scripts/<name>": allowed-hostnames, container-name, env-local-dist,
gpu-device, host-hostname, host-time-zone, token-import-cleanup, relabel-preflight (its pure cases
only) and token-mode (some of its cases). Port the residual cases of the last two first (Task 1.6).
rootless-guard, selinux-verdict, git-signing, container-limits and agent-choice are ported.

## Tier 1: small, guarding a silent or leaking failure

1. gitignore-safety [109]: the tracked template is let through, the untracked file beside it stays
   ignored, tracked session data stops the launch. A leak guard.
2. git-preflight [92]: the container's git must read the workspace, else sessions start with no git
   and no hooks daemon, silently.
3. project-env [81]: the project's env file then its local file; the local file wins.
4. flag-check [71]: which arguments the fail-fast flag check judges.
5. build-failure-prompt [92]: a team seat started on a failed build must not join its team silently.

## Tier 2: medium, security or data

6. token-handoff [645]: the caller's exported token handed to the launcher re-run inside tmux.
7. ssh-handling [983]: deploy-key alias resolution and forwarded-agent handling. High risk, large:
   two batches.
8. container-menus [269].
9. compose-restore [512]: launch prompts nobody can answer must not start a project's services.
10. lifecycle [445]: the maximum-age, run-for and until options.
11. launch-args-capture [132].
12. network-version-probes [154].
13. network-disconnect [684].

## Tier 3: reboot and session machinery, large and interlocked

14. session-registry [857]: restore after a reboot reads nothing else.
15. restart-request [705].
16. restore-askpass [540].
17. tmux-targets [415]: needs a real tmux server.
18. sessions-take-over [402].
19. sessions-reboot [1395].
20. info-flags [422].
21. token-usage-output [202].
22. token-usage-command [473].
23. agent-bus [196].
24. teams [1352].
25. teams-command [1630].
26. cc-teams [352].
27. agent-browser-session-guard [386].
28. 29. the two Python helpers: the lifecycle plugin test and the chooser-texts test.

Several of tier 3 drive Go binaries that already live here with their own Go tests: for those, port
only the integration cases, after checking what the Go tests carry.

## Stay in fedora-desktop, or not a port

- image-build-lock [819]: kept until the ccy import, by fedora-desktop's plan, and travels with it:
  a port, but held (Task 4.1).
- container-version-hook [912]: tests fedora-desktop's pre-commit hook, which that repository
  retires with its trees: no port. Its gate over the one-key agent's version is the one part that
  may be ccy-side: check.
- ssh-probe [135]: a diagnostic run by hand on a host, not a test.
- The Ansible play, template and drop-in checks inside container-limits, and the play-hint check
  inside agent-choice: fedora-desktop's own, they stay there.
