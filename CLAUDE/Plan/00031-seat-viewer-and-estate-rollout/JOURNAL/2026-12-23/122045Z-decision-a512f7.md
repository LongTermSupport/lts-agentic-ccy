## 12:20 · decision · —

## The nickname branch is to be finished, not held

The hold line said the branch waits for a teamchat release carrying the nickname field. That was
already true when it was written: teamchat v0.1.67 and later tags carry it on the served roster
(`internal/member/records/records.go`, `Member.Nickname`). The hold reason came from Plan 00026,
written when the pin was v0.1.25, and was repeated without checking the released tags.

The owner's rule for held branches: one with value is finished and merged. What is left is Plan
00026 Tasks 2.2 and 2.3, after a signed merge of `main` into `ci/nickname-219`.
