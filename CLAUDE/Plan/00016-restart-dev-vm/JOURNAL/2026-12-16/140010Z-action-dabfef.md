## 14:00 · action · — — Task 2.1 done

Task 2.1 is done: RunToReboot winds every session down together, applies the barrier (the reboot is reached only when every session compacted; a session with no answer counts as not compacted) and ccy-sessions restart-vm --no-reboot runs it over the real wind-down and never reboots. Commit 51bbed4 on ci/restart-vm. The Go gate fails only on tests needing tmux and the tracked pycompat Unicode test. Next is Task 3.1, the post-boot half and the table.
