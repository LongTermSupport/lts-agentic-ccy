## 17:55 · decision · —

Review round: set-going's owner is a running session, so a listed one whose launcher has returned
no longer counts. The token failover's move now waits out the ended session's processes by the
close's own code before it writes the record back. An interrupt must not cut that wait short; that
change and its test are next.
