## 09:00 · correction · 08:58 — Whole-repository proof is the release tag run

The "reports nothing" run named in the last entry (`52259719075`) is not proof on its own: a
push of a code change runs go-qa over the changed packages only. The proof is the full run on
release tag `v0.1.116` (`52251884826`, `79d7b4eb8`): `analyzers`, `project-rules-tagged` and
`project-rules-qa` passed on both architectures. No Go source but one test file has changed
between that commit and `2cb7c2ce5`.
