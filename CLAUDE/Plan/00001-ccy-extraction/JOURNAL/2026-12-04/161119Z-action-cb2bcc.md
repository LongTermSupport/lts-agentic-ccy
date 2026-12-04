## 16:11 · action · — — Repository scaffolded

Repository scaffolded for ccy's arrival (Task 1.1).

- Base files on `main` (`3bc8cdc`), then on `ci/setup`: the Go module with the `version` package
  and go-qa-ci pinned by `qa/go.mod` (`cfa062c`), the CI workflow (`0575523`, green on the first
  run, `main` fast-forwarded to it), the hooks daemon 3.76.0 in the strict set (`2978e0a`).
- go-qa-ci's release tools (golangci-lint, ast-grep, gitleaks, actionlint) are pinned for
  linux/amd64 only at the pinned commit, so `go-qa (arm64)` runs the tools built from Go source
  and the amd64 job runs the rest. go-qa-ci pull request 24 adds the arm64 pins; Task 1.2 switches
  the job then.
- actions-qa-ci 0.2.0 has no `docsOnly.exempt`, so the workflow takes the docs-only path filter
  and a docs-only commit is checked by a manual run (`gh workflow run ci.yml --ref ci/<topic>`)
  before `main` moves to it.
- Branch protection on `main`: the six CI jobs required (strict), signed commits, admins
  included, linear history, no force-push, no deletion.
- Every standing authorisation is left off: each relaxes a restriction, so recording one is the
  owner's call.
