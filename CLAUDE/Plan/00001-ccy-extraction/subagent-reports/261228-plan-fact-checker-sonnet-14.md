# Fact check: Plan 00001, the changed text of tasks 2.8 and 2.19

Scope: only the claims the diff adds or changes. Judged against the current tree; nothing was run.

## Refuted

None.

## Claims

| #   | Quoted claim                                                                                          | Verdict           | Evidence                                                                                                                                                                                 |
| --- | ----------------------------------------------------------------------------------------------------- | ----------------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| 1   | "go-qa-ci v0.16.0 lets a project stage mark itself `docs_only = true`"                                | UNVERIFIABLE-HERE | The tree pins v0.14.0 (`qa/go.mod:11`) and holds no go-qa-ci source. The v0.16.0 stage schema would settle it.                                                                           |
| 2   | "The pin here moves to it (the workflows and `qa/go.mod` together)" (the premise: the pin is in both) | VERIFIED          | `.github/workflows/ci.yml:49,61`, `.github/workflows/public-safety.yml:42,44` (`uses:` and `go-qa-ci-ref`), `qa/go.mod:11`.                                                              |
| 3   | "A tracked entry that is not on disk is taken for a submodule not checked out"                        | VERIFIED          | `qa/doclinks/doclinks.go:229-231`, and its comment at `:222-223`.                                                                                                                        |
| 4   | "so a link under the path of a tracked file deleted in the working tree passes too"                   | VERIFIED          | The list is the index (`qa/cmd/qa-doc-links/main.go:82`); a target under an entry missing on disk returns no fault (`doclinks.go:201-204,225-231`). By reading; no test names this case. |

The mark on `doc-links`, the two docs-only runs and what closes the task are intentions, not
claims about the tree.

## Notes for task 2.8 (not refutations)

- The "after" push has to be docs-only as the Scope job measures it. A change to a workflow or
  `qa/` runs the full suite (`.github/workflows/ci.yml:27-28`), and the bump changes both. A
  `ci/` branch still carrying the bump relative to `main` would likely not be a docs-only run.
  How go-qa-ci picks the base is in its own workflow, not in this tree.
- The comment at `qa/go-qa.toml:185-186` says CI's docs-only run does not run `doc-links`. It
  stops being true once the stage carries the mark.
