## 06:48 · correction · 06:43

Correction to the go-qa-ci v0.30.1 entry: an independent read of the commit found test reads that
no `[[test.reads]]` entry covered. Every test that takes the repository root was then read, and the
entries completed in a second commit, including for packages the check does not report. No check
can tell that an entry is complete.
