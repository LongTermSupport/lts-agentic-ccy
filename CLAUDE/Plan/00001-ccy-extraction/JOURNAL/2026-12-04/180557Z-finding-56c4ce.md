## 18:05 · finding · — — go-qa-ci reusable workflows on the ci branch

On `ci/go-qa-ci-reusable` CI and public safety now call go-qa-ci's reusable workflows at
`0b9a0f0`; the first run was green with every check under its new `<caller job> / <inner job>`
name. On a branch other than `main` go-qa-ci's Scope job measures the whole branch against
`origin/main`, so while the branch carries the workflow change every push on it is a
`judge-change` and runs the full suite: this documentation-only push included. The docs-only and
diff modes can first be seen on the first push after `main` holds these workflows.
