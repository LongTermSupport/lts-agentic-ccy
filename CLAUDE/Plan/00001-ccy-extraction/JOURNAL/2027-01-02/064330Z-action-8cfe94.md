## 06:43 · action · —

go-qa-ci v0.30.1 taken on ci/go-qa-ci-0.30: module and workflow pins; 26 packages reported
(`gqaci.testreads.undeclared`), each given a `[[test.reads]]` declaration in `qa/go-qa.toml`.
Four QA packages that walk every listed file declare `**`; the others name the files or trees
their tests open or build. actions-qa-ci unchanged.
