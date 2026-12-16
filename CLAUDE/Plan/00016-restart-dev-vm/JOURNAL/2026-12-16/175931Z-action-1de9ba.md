## 17:59 · action · — — Task 5.1: warning first, docs and release 0.1.39

Task 5.1 landed and released as 0.1.39 (merge 586a963, CI green, signature verified).

What it adds to Task 4.2: at the coordinator's direction the full run warns the project of every
live session before it winds anything down, as notify going-down does, through a Warning seam the
tests fake. A "notice <minutes>|off" line in the operator's declaration sets it; it is on by
default and says the wind-down's own bound. It is made after every refusal is answered, so a
refused run warns nobody. A warning that fails stops the run before anything is wound down; a
warning made is withdrawn with reboot-cancelled when the run then fails.

Independent review found that a warning delivered project by project can fail part-way with some
projects already told, which nothing withdrew: fixed, test first. It also pointed at the
withdrawal sharing the run's context, which a signal would cancel: checked, a real gap, fixed by
withdrawing on a context the run's cancellation does not reach, test first.

Docs: the "Restarting a whole machine unattended" section of docs/ccy.md, the changelog entry and
CCY_VERSION 0.1.39.

Scope decision: this repository ships no unit files, so the one-shot unit that runs
restart-vm --post-boot after the restore unit is the host provisioning's, requested on issue 206
with its exact command. The plan says so.
