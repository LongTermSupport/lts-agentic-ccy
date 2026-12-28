## 10:10 · finding · — — doc-links does not run on a docs-only push

Task 2.7 green: CI 52270340523 and Public safety 52270340280 success on `f88e7ef7d`. The fact
check of the new rows found, and the go-qa-ci v0.14.0 sources confirm, that a docs-only CI run
selects its tools by name and so takes no project stage: `doc-links` does not run there. Row 2.8,
`CLAUDE/QA.md` and the stage's comment say so. Next on this branch: one run with the
`CLAUDE/Plan/` skip taken out, to count what it hides, then reverted.
