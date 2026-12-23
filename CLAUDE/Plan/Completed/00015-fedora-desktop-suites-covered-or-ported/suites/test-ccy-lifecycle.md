# test-ccy-lifecycle

The suite `scripts/test-ccy-lifecycle.bash` of fedora-desktop tested the host half of `--max-age`,
`--run-for` and `--until` (`lib/session-lifecycle.bash`), the launcher's restart hand-off and how
the launcher and the image carry the options. The plugin half is tested by
`internal/ccylaunch/lifecyclerelaunch_test.go`. All rows are ported in
`internal/ccylaunch/lifecycle_test.go`; the 13 duration and 11 until refusals, which the bash suite
counted as three checks each, are one table row each here.

| Case | The ccy test that asserts it |
| --- | --- |
| `parse_duration`: 90m, 12h, 3d, 1d12h, 1h30m, 2d3h4m, and leading zeros as decimal | `TestLifecycleDurationsAreReadStrictly` |
| `parse_duration`: 13 malformed values are refused with nothing on stdout and what is accepted on stderr | same test |
| `describe`: 5400s, 129600s, 60s, 2592000s | same test |
| `parse_until` (TZ=UTC, now 12:00): later today, tomorrow when passed or equal, today at 12:01, 00:00 and 23:59 | `TestLifecycleUntilIsTheNextTimeOfDay` |
| `parse_until`: 11 malformed values are refused with nothing on stdout and the HH:MM form on stderr | same test |
| `validate_options`: nothing given leaves every feature off | `TestLifecycleOptionsAreValidatedAsAWhole` |
| `validate_options`: `--max-age` 3d, the 30m floor and 30d ceiling, below, above, 0m and garbage (with the range said) | same test |
| `validate_options`: `--run-for` 2h, the 1m floor, 0m and garbage | same test |
| `validate_options`: `--until` 17:30 and garbage; `--run-for` with `--until` refused (use one); `--max-age` with `--run-for` allowed | same test |
| `validate_options`: a feature with `--no-supervise` is refused (and says why); no feature with it is fine | same test |
| Supervisor: none refuses a feature, naming the missing supervisor, and no feature is still fine | `TestLifecycleNeedsTheProjectsSupervisorToTakeThePlugin` |
| Supervisor without the plugin API: `--until` refused, saying to upgrade the hooks daemon | same test |
| Supervisor on another plugin API major refused, naming both majors | same test |
| A host `CCY_CLAUDE_WRAPPER` is left to the entrypoint to judge | same test |
| `CCY_MAX_AGE` is the default; `--max-age` beats it; a bad one is refused naming the variable | `TestLifecycleHostDefaultsAreReadAndRefusedByName` |
| `CCY_RESTART_WARN_MINUTES` reaches the plugin, is ignored without a maximum age, refuses 0 241 abc -3 1000, takes empty as the default, and must be shorter than the maximum age | same test |
| A relaunch takes the carried deadline and consumes it; an explicit `--run-for` beats it; a carried deadline that is not an epoch is refused | `TestLifecycleARelaunchKeepsTheDeadline` |
| `finalize`: `--run-for` is added to the launch time, what is in force is said, each launch gets its own id of the shape the plugin accepts | `TestLifecycleFinalizeResolvesTheDeadlineAtLaunch` |
| `finalize`: `--until` is resolved at launch; with no option nothing is announced and no deadline is set | same test |
| Registry: `--max-age` is kept with its value, `--run-for` and `--until` dropped with theirs | `TestLifecycleARelaunchKeepsMaxAgeAndDropsRunForAndUntil` |
| A relaunch keeps `--max-age` and drops `--run-for`, `--until`, and the value of `--run-for` is not an opening message | same test |
| Restart hand-off: a restart consumes the request and leaves `restarted.json`; the relaunch carries the deadline and drops `--run-for` | `TestLifecycleTheRestartHandOffCarriesTheDeadlineAndDropsRunFor` |
| Restart hand-off: without a deadline nothing is carried; neither the launcher nor the library touches `restarted.json` outside comments | same test |
| Entrypoint hands the command to `ccy-start-claude` and exports the lifecycle settings | `TestLifecycleTheLauncherAndTheImageCarryTheOptions` |
| Launcher: sources the library, lists it in `CCY_LIBS`, parses and documents each of the three flags, knows them in the suggestion list | same test |
| Launcher: passes the four `CCY_LIFECYCLE_*` variables into the container, validates after parsing, resolves the deadline just before the container starts | same test |
| Image: the Dockerfile label and `REQUIRED_CONTAINER_VERSION` agree, the plugin directory is shipped root owned (755, 644), the plugin source exists and declares the API major the host probes for | same test |
| Libraries: every `lib/*.bash` is found (at least 11) | same test |

Not ported, and not missing: the rows that check fedora-desktop's own playbook and release pin (the
play copying the plugin into the build context, installing each lib the pin's `ccy_libs` names, and
`ccy_release_libs` being the pin's list). They test how fedora-desktop installs ccy, so they stay
with fedora-desktop; this repository is the release the pin names.

MISSING rows: none.
