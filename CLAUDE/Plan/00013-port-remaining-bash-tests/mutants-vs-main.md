# Recorded mutants against main's port of each suite

Method: each mutant I recorded while closing reviewers' survivors was applied to main's tip (merge of ci/failover-autostart-marker) and run against main's own test file for the suite. Every mutant main's tests let live was then run against this branch's version of the same file. A mutant this branch kills is a case worth folding into main's file, written in main's style and helpers.

A mutant both versions let live is not listed: the mapping from recorded mutant file to suite is by name, so such a mutant is probably killed by a test in another file.

No mutant of networkdisconnect, restarthandler or teamswiring is killed by this branch and missed by main: nothing to fold in for those three.

## imagebuildlock

| mutant | recorded in | library file |
| --- | --- | --- |
| changed | ilock.tsv | files/var/local/claude-yolo/lib/image-build-lock.bash |
| claude-is | ibuild.tsv | files/var/local/claude-yolo/lib/image-build.bash |
| project-rebuild | ibuild.tsv | files/var/local/claude-yolo/lib/image-build.bash |
| cache-rm | ibuild.tsv | files/var/local/claude-yolo/lib/image-build.bash |
| hash-compare | ibuild.tsv | files/var/local/claude-yolo/lib/image-build.bash |
| before-fail | iprune.tsv | files/var/local/claude-yolo/lib/image-build-prune.bash |
| replaced-msg | iprune.tsv | files/var/local/claude-yolo/lib/image-build-prune.bash |

## restoreaskpass

| mutant | recorded in | library file |
| --- | --- | --- |
| probe-agent-not-killed | askmutA.tsv | files/var/local/claude-yolo/lib/ssh-handling.bash |
| discard-keeps-copy | askmutA.tsv | files/var/local/claude-yolo/lib/ssh-handling.bash |
| container-drops-earlier-options | askmutA.tsv | files/var/local/claude-yolo/lib/ssh-handling.bash |
| container-stage-exported | askmutA.tsv | files/var/local/claude-yolo/lib/ssh-handling.bash |
| ordinary-launch-unlocks | askmutA.tsv | files/var/local/claude-yolo/lib/ssh-handling.bash |
| restore-skips-file-check | askmutA.tsv | files/var/local/claude-yolo/lib/ssh-handling.bash |
| restore-without-agent-continues | askmutA.tsv | files/var/local/claude-yolo/lib/ssh-handling.bash |
| wrong-key-not-failed | askmutA.tsv | files/var/local/claude-yolo/lib/ssh-handling.bash |
| ep-ordinary-uses-askpass | askmutB.tsv | files/var/local/claude-yolo/entrypoint.sh |
| ep-askpass-not-forced | askmutB.tsv | files/var/local/claude-yolo/entrypoint.sh |
| ep-askpass-exported | askmutB.tsv | files/var/local/claude-yolo/entrypoint.sh |
| ep-finish-keeps-copy | askmutB.tsv | files/var/local/claude-yolo/entrypoint.sh |
| ep-mount-moved | askmutB.tsv | files/var/local/claude-yolo/entrypoint.sh |
| probe-agent-not-killed | askmutS.tsv | files/var/local/claude-yolo/lib/ssh-handling.bash |
| discard-keeps-copy | askmutS.tsv | files/var/local/claude-yolo/lib/ssh-handling.bash |
| container-drops-earlier-options | askmutS.tsv | files/var/local/claude-yolo/lib/ssh-handling.bash |
| container-stage-exported | askmutS.tsv | files/var/local/claude-yolo/lib/ssh-handling.bash |
| ordinary-launch-unlocks | askmutS.tsv | files/var/local/claude-yolo/lib/ssh-handling.bash |
| restore-skips-file-check | askmutS.tsv | files/var/local/claude-yolo/lib/ssh-handling.bash |
| restore-without-agent-continues | askmutS.tsv | files/var/local/claude-yolo/lib/ssh-handling.bash |
| wrong-key-not-failed | askmutS.tsv | files/var/local/claude-yolo/lib/ssh-handling.bash |
| probe-copy-not-discarded-on-stop | askmutS2.tsv | files/var/local/claude-yolo/lib/ssh-handling.bash |
| probe-agent-not-killed | askmutS2.tsv | files/var/local/claude-yolo/lib/ssh-handling.bash |
| discard-keeps-copy | askmutS2.tsv | files/var/local/claude-yolo/lib/ssh-handling.bash |
| container-drops-earlier-options | askmutS2.tsv | files/var/local/claude-yolo/lib/ssh-handling.bash |
| container-stage-exported | askmutS2.tsv | files/var/local/claude-yolo/lib/ssh-handling.bash |
| ordinary-launch-unlocks | askmutS2.tsv | files/var/local/claude-yolo/lib/ssh-handling.bash |
| restore-skips-file-check | askmutS2.tsv | files/var/local/claude-yolo/lib/ssh-handling.bash |
| restore-without-agent-continues | askmutS2.tsv | files/var/local/claude-yolo/lib/ssh-handling.bash |
| wrong-key-not-failed | askmutS2.tsv | files/var/local/claude-yolo/lib/ssh-handling.bash |
| restore-skips-file-check | askmutS3.tsv | files/var/local/claude-yolo/lib/ssh-handling.bash |
| restore-without-agent-continues | askmutS3.tsv | files/var/local/claude-yolo/lib/ssh-handling.bash |

## composerestore

| mutant | recorded in | library file |
| --- | --- | --- |
| refuse-name | compmut.tsv | files/var/local/claude-yolo/lib/network-management.bash |
| refuse-name | compmut2.tsv | files/var/local/claude-yolo/lib/network-management.bash |

## ccteams

| mutant | recorded in | library file |
| --- | --- | --- |
| take-failure-continues | ccteamsmut.tsv | files/var/local/claude-code/cc-teams.bash |
| cmd-bus-flag | ccteamsmut.tsv | files/var/local/claude-code/cc-teams.bash |
| take-failure-continues | ccteamsmut2.tsv | files/var/local/claude-code/cc-teams.bash |
| cmd-bus-flag | ccteamsmut2.tsv | files/var/local/claude-code/cc-teams.bash |
| take-failure-continues | ccteamsmut3.tsv | files/var/local/claude-code/cc-teams.bash |
| cmd-bus-flag | ccteamsmut3.tsv | files/var/local/claude-code/cc-teams.bash |
| take-failure-continues | ccteamsmut4.tsv | files/var/local/claude-code/cc-teams.bash |
| cmd-bus-flag | ccteamsmut4.tsv | files/var/local/claude-code/cc-teams.bash |

## networkprobes

| mutant | recorded in | library file |
| --- | --- | --- |
| container-failed | npmut-go.tsv | internal/ccylaunch/netcheck.go |
| exit-no-internet | npmut-go.tsv | internal/ccylaunch/netcheck.go |
| unchecked-prefix | npmut-go.tsv | internal/ccylaunch/netcheck.go |
| registry-error | npmut-go2.tsv | internal/ccylaunch/netcheck.go |


# Second measurement: suites whose files differ in name between main and this branch

Main files compared: container menus against dockerhealth_test.go; lifecycle against lifecycle_test.go and lifecyclerelaunch_test.go; Quick Launch against the teamsargs, teamsquick, teamsquicksaved, teamssummary and teamslauncher tests; seats and replay against teamsseats, teamsargs and teamsquick. Same method as above: a mutant listed here is killed by this branch and missed by main's files.

## containermenus

| mutant | library file |
| --- | --- |
| scan-inspect-list | files/var/local/claude-yolo/lib/docker-health.bash |
| stale-blank-name | files/var/local/claude-yolo/lib/docker-health.bash |
| stale-empty-test | files/var/local/claude-yolo/lib/docker-health.bash |
| stale-failed-branch | files/var/local/claude-yolo/lib/docker-health.bash |
| stale-no-created | files/var/local/claude-yolo/lib/docker-health.bash |
| stale-no-exited | files/var/local/claude-yolo/lib/docker-health.bash |
| stale-no-filter | files/var/local/claude-yolo/lib/docker-health.bash |
| top-elif-range | files/var/local/claude-yolo/lib/docker-health.bash |
| top-list-fail | files/var/local/claude-yolo/lib/docker-health.bash |
| zombie-list-fail | files/var/local/claude-yolo/lib/docker-health.bash |
| zombie-sel-hi | files/var/local/claude-yolo/lib/docker-health.bash |
| zombie-sel-lo | files/var/local/claude-yolo/lib/docker-health.bash |

## lifecycle

| mutant | library file |
| --- | --- |
| age-boundary | files/var/local/claude-yolo/supervisor-plugins/ccy_lifecycle.py |
| age-range | files/var/local/claude-yolo/supervisor-plugins/ccy_lifecycle.py |
| deadline-boundary | files/var/local/claude-yolo/supervisor-plugins/ccy_lifecycle.py |
| deadline-marker | files/var/local/claude-yolo/supervisor-plugins/ccy_lifecycle.py |
| deadline-once | files/var/local/claude-yolo/supervisor-plugins/ccy_lifecycle.py |
| deadline-positive | files/var/local/claude-yolo/supervisor-plugins/ccy_lifecycle.py |
| launch-id-shape | files/var/local/claude-yolo/supervisor-plugins/ccy_lifecycle.py |
| nothing-configured | files/var/local/claude-yolo/supervisor-plugins/ccy_lifecycle.py |
| other-launch | files/var/local/claude-yolo/supervisor-plugins/ccy_lifecycle.py |
| prune-age | files/var/local/claude-yolo/supervisor-plugins/ccy_lifecycle.py |
| prune-keep | files/var/local/claude-yolo/supervisor-plugins/ccy_lifecycle.py |
| prune-own | files/var/local/claude-yolo/supervisor-plugins/ccy_lifecycle.py |
| prune-window | files/var/local/claude-yolo/supervisor-plugins/ccy_lifecycle.py |
| restart-audited | files/var/local/claude-yolo/supervisor-plugins/ccy_lifecycle.py |
| standdown | files/var/local/claude-yolo/supervisor-plugins/ccy_lifecycle.py |
| start-reset | files/var/local/claude-yolo/supervisor-plugins/ccy_lifecycle.py |
| started-bool | files/var/local/claude-yolo/supervisor-plugins/ccy_lifecycle.py |
| warn-clamp | files/var/local/claude-yolo/supervisor-plugins/ccy_lifecycle.py |
| warn-once | files/var/local/claude-yolo/supervisor-plugins/ccy_lifecycle.py |
| warn-range | files/var/local/claude-yolo/supervisor-plugins/ccy_lifecycle.py |
| warn-saved | files/var/local/claude-yolo/supervisor-plugins/ccy_lifecycle.py |
| warn-shorter | files/var/local/claude-yolo/supervisor-plugins/ccy_lifecycle.py |
| warned-bool | files/var/local/claude-yolo/supervisor-plugins/ccy_lifecycle.py |

## quicklaunch

| mutant | library file |
| --- | --- |
| always-unattended | files/var/local/claude-yolo/claude-yolo |
| ask-clear | files/var/local/claude-yolo/lib/launch-summary.bash |
| empty-ends | files/var/local/claude-yolo/lib/launch-summary.bash |
| gate-keys | files/var/local/claude-yolo/claude-yolo |
| gate-network | files/var/local/claude-yolo/claude-yolo |
| gate-no-network | files/var/local/claude-yolo/claude-yolo |
| gate-token | files/var/local/claude-yolo/claude-yolo |
| network-from-config | files/var/local/claude-yolo/claude-yolo |
| required-keys-ssh | files/var/local/claude-yolo/claude-yolo |
| roles-saved | files/var/local/claude-yolo/lib/launch-summary.bash |
| skip-teams-cond | files/var/local/claude-yolo/lib/launch-summary.bash |
| summary-exit | files/var/local/claude-yolo/lib/launch-summary.bash |
| token-nochoice | files/var/local/claude-yolo/lib/launch-summary.bash |
| unattended-flag | files/var/local/claude-yolo/claude-yolo |

## seatsreplay

| mutant | library file |
| --- | --- |
| status-id | files/var/local/claude-yolo/lib/agent-bus-membership.bash |

## Result on the merged tree

The mutant counts below are distinct mutant names: a name recorded in several mutant files (restoreaskpass, composerestore and ccteams repeat theirs) counts once. The library file a mutant changes is the one its table names, which is not always under files/var/local/claude-yolo (networkprobes also changes internal/ccylaunch/netcheck.go, ccteams files/var/local/claude-code/cc-teams.bash).

Each suite's mutants above were applied, one at a time, to the library file named in its table in a clone of this branch's tip (main merged in, main's own test files kept whole, the fold files added), and the suite's tests run. Every mutant listed is killed; none survives. A mutant is counted killed when at least one test fails with it applied and the same tests pass on the unmutated file.

| suite | mutants | killed | survived | fold file that kills them |
| --- | --- | --- | --- | --- |
| imagebuildlock | 7 | 7 | 0 | imagebuildjudge_test.go |
| restoreaskpass | 14 | 14 | 0 | restoreaskpassfold_test.go |
| composerestore | 1 | 1 | 0 | composerestorefold_test.go |
| ccteams | 2 | 2 | 0 | ccteamsfold_test.go |
| networkprobes | 4 | 4 | 0 | networkprobesfold_test.go |
| containermenus | 12 | 12 | 0 | containermenusfold_test.go |
| lifecycle | 23 | 23 | 0 | lifecyclefold_test.go |
| quicklaunch | 14 | 14 | 0 | quicklaunchfold_test.go, quicksummaryfold_test.go |
| seatsreplay | 1 | 1 | 0 | agentbusseatsfold_test.go |
| networkdisconnect, restarthandler, teamswiring | 0 | 0 | 0 | none needed: main's tests already kill every recorded mutant |

The lifecycle fold's commit message names its world type `lcfLifecycleWorld`; no such type exists. The type is `lcWorld` and only its constructor was renamed, to `lcfNewLifecycleWorld`.

The suites without a recorded-mutant comparison (teamslaunch against main's teamslauncher, tmuxtargets, takeover, tokenmode, relabel, quickteam and the others this branch carried) are kept as this branch wrote them, with the helpers they need moved into tier3helpers_test.go; no mutant was recorded for them, so there is nothing to measure against main.
