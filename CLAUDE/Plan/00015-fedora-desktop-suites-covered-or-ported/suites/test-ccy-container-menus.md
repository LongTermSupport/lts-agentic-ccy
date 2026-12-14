# test-ccy-container-menus

The suite `scripts/test-ccy-container-menus.bash` of fedora-desktop tested ccy's two container menus
and the Docker side of the cross-engine network cleanup (`lib/docker-health.bash`,
`lib/docker-network-cleanup.bash`), and how the launcher calls them. Each row is one case of the
suite. No other ccy test asserts any of them: `internal/ccylaunch/difftest/sessions_test.go` only
checks that a `pgrep -f` pattern in the library matches the launch line. All rows are ported in
`internal/ccylaunch/dockerhealth_test.go`.

The cleanup rows follow the front as it is now (it reads the engine's posture and looks each
container up before it stops it), not the call order of the old bash suite, so the logged calls
leave out `info`, `ps --all` and `network ls`.

| Case | The ccy test that asserts it |
| --- | --- |
| Existing-containers menu, unattended: continues alongside without asking, says so, shows no menu | `TestTheExistingContainersMenuNeverLoopsOnInputNobodyAnswers` |
| Attended, input closed: gives up with 2, saying no answer came | same test |
| Three wrong answers: gives up with 2 after two re-prompts | same test |
| A wrong answer, then c: continues | same test |
| q: the person quits (1) | same test |
| A listing that failed fails the launch (2), with the engine's cause, no menu | `TestListingsAndStopsSayWhatFailed` |
| s: a stopped container continues, ticked | same test |
| s: a container the store no longer has is already gone, and continues | same test |
| s: a stop that failed fails the launch (2) with the engine's cause, never "may already be stopped" | same test |
| Orphans, a: a stop that failed fails the launch (2) and does not say they all stopped | same test |
| The stale cleanup whose listing failed is a failure (1) with the engine's cause | same test |
| `ccy --top` whose listing failed is a failure (1), never "No CCY containers" | same test |
| The zombie scan whose listing failed is a failure (1) with the engine's cause | `TestTheZombieScanFailsOnAnEngineFailureAndSkipsAContainerThatExited` |
| The zombie scan whose inspect failed on a listed container is a failure (1), never "not a zombie" | same test |
| The zombie scan skips a container that exited before its inspect | same test |
| The zombie scan finds a TTY container with no run process | same test |
| Orphaned-containers menu, unattended: leaves them running, says so | `TestTheOrphanedContainersMenuNeverLoopsOnInputNobodyAnswers` |
| Orphans, attended, input closed: gives up with 2 | same test |
| Orphans, three wrong answers: gives up with 2 | same test |
| Orphans, i: continues | same test |
| Cleanup a: stops the network's containers, then removes it | `TestTheDockerNetworkCleanupStopsOnTheFirstFailure` |
| Cleanup a: a network already gone goes on to the next | same test |
| Cleanup a: a removal that failed stops the cleanup, with the engine's words | same test |
| Cleanup a: a stop that failed stops the cleanup, the network left | same test |
| Cleanup a: a listing that failed stops the cleanup, nothing stopped | same test |
| Cleanup a: an engine warning is never read as a container name | same test |
| Cleanup b: stops every running container, then prunes | same test |
| Cleanup b: no container running: prunes | same test |
| Cleanup b: a stop that failed stops the cleanup, nothing pruned, never "(continuing)" | same test |
| Cleanup b: a listing that failed stops the cleanup, nothing pruned | same test |
| Cleanup b: a prune that failed is a failure, never "pruned" | same test |
| An unknown cleanup mode is refused (64) | same test |
| Launcher: the cross-engine menu's a and b run the cleanup and stop on its failure | `TestTheLauncherCallsTheMenusAndTheCleanupAsTheLibraryNeeds` |
| Launcher: nothing in it goes on past a stop | same test |
| Launcher: a headless launch takes the unattended answers | same test |
| Launcher: both menus are called with the no-prompts flag | same test |
| Launcher: a menu with no answer (2) fails the launch, q (1) exits 0 | same test |

MISSING rows: none.
