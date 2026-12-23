## 10:51 · blocker · — — Two criteria blocked on the play side and the operations hold

The two success criteria left cannot be met from the ccy repository, and the evidence is checked, not assumed.

1. A seat on a host with a token list and the timer enabled moves with no action by anyone: the ccy side is on main (the units, the enable verb, the move, the compaction), and tests show the move on a fake host. Showing it on a real host needs the host's play to install the units and a token list, and Task 3.2 records that installing on a real host waits for the operations hold.

2. No other repository writes a ccy unit: this is the play-side issue filed in the fedora-desktop repository (fedora-desktop#627), checked open on 15 Dec. Its stated blocker, the ccy unit-install verb, shipped long ago; what is left is that repository's own work, a play change to call the verb, filed there as low priority.

Neither needs a change here. Cleared by: the coordinator releasing the operations hold for a real-host install, and the fedora-desktop seat landing the play change. Until then this plan is blocked on those two, and nothing is left for this seat to build.

Resume: when either arrives, read the host's report or the play change against the two criteria, tick what it shows, and close the plan.
