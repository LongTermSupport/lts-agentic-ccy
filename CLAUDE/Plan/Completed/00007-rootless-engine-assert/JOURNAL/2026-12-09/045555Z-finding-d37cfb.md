## 04:55 · finding · —

The launcher asks the engine for its posture at one place, after the uid-0 guard, and issue 135's
assertion is there and sound: engine_rootless_verdict reads the engine's own report, unknown is a
refusal, and the parity scenarios engine-podman-rootful, engine-docker-rootful and engine-info-fails
hold it. What the issue did not say: engine verbs that run something come before it. The recorded
call list of engine-podman-rootful has `podman run ... -e CLAUDE_CODE_OAUTH_TOKEN ... claude-yolo`
(the token validation) ahead of `podman info`. `ccy --help` runs `claude --help` in a container,
flag validation does the same, and the token create and update flows run a container with the
GitHub token in its environment, all before the assertion at the launcher's line 1780.

Class: a security-relevant fact the engine owns is read after the work that depends on it. The
sweep of the engine verbs in the launcher: run (7 sites), build (3), rm, stop, commit, network
connect, update, disconnect, unshare; the Go engine package has the verdict but no production
caller, since the Go front hands launching to the bash launcher.
