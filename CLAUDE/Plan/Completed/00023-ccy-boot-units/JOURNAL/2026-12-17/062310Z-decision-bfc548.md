## 06:23 · decision · — — ccy owns the three boot units and the drop-in; design from scratch

The coordinator agreed that ccy owns the text of the restore, set-going and post-boot units and of the
restore's passphrase drop-in, and that the installing play installs by calling the verb and supplies
only host values (linger, the passphrase file path, the compact floor). The installing play had added
the post-boot unit as a third unit that orders itself after the other two by name and waits on the
set-going unit in an inline loop, which is the drift this ends: a ccy rename would have broken it
silently, and the unit `PATH` rule only reads ccy's own text.

No earlier draft of the verb exists in this repository (no branch, commit or plan text), so the design
is new. Two points the existing code decides: the shared installer in `internal/userunit` enables with
`--now`, which would start a restore and restart running sessions, so it needs an enable-without-start
mode; and its disable removes unit files but not an emptied drop-in directory.

Asked by the coordinator: a test that the post-boot unit orders after set-going by the name ccy itself
defines (Phase 1), an independent review, and a release that names the verb. The first real
`restart-vm` run uses whichever units are live that day; the coordinator tells the run's owner if the
verb changes its steps.
