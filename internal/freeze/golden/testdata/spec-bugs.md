# The latent bugs the freeze port fixes

The numbered items of the freeze spec's section 10 that the port fixes on purpose (tag F), as
the spec numbers them. `deviations.json` names these numbers in each entry's `bugs`, and
`specbugs_test.go` holds every number there to a line below. Items the spec keeps for parity (K)
or leaves alone (N) are not listed: a deviation naming one is wrong, because the port reproduces it.

The spec's own file stays where it was; this list is this repository's copy and changes only by an
edit made in the same commit as the deviation it concerns.

01. **F. stderr merged into parsed stdout**
02. **F. fzf failure is treated as a normal leave**
03. **F. unquoted `for word in $value` in `identity_values`**
04. **F. duplicate names are acted on twice**
05. **F. `select_identity` exits the whole session**
06. **F. plain `sudo` after the one-time authentication**
07. **F. "Thaw them with" and the freeze note describe attempts, not successes**
08. **F. status lost on an emptied machine**
09. **F. locale-dependent ordering**
12. **F. terminal guard `-r /dev/tty`**
13. **F. two sources of truth for a network group**
14. **F. separator detection is incomplete**
18. **F. IPv4 parse accepts `999.1.1.1` and `-o -m1` can yield two matches from one line.**
22. **F. `list` with a target is rejected after preflight and a full inventory load**
25. **F. the unreadable note repeats**
26. **F. startup loads twice**
27. **F. the fzf screens say nothing of where the person is**
28. **F. an Esc typed just before another key is lost**
29. **F. the lxc freeze note promises a lease renewal every thaw makes**
30. **F. a refused sudo is said without why**
