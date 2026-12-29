## 18:35 · action · — — task 1.3 started

Task 1.3 starts: a test on the restart package's fakes, with no tmux and no real session, and one
assertion that shutdown's finding hands over a `cc` session that holds a seat.

About task 1.4: the help's sentence that neither seat line makes the exit 1 rests on reading
`internal/sessions/restore.go` and `seatpass.go`. The test checks the line kinds, not that sentence.
An over-long line of that test is wrapped here.
