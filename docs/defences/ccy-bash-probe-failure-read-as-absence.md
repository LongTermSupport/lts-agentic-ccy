# ccy-bash-probe-failure-read-as-absence

## What it flags

A probe in ccy's shell (`pgrep`, a `container_cmd` listing or inspect, `git config --get`,
`git remote`, `ssh -G`, `$compose_cmd ps`) whose failure is taken as "there is none": negated or
used as a condition, piped on, substituted into a test, turned into an empty or zero value, or
branched on with its stderr thrown away.

## Why

A probe that could not answer exits non-zero, as one that found nothing does. An engine that is
busy or stopped then reads as a missing image or network, and ccy builds, offers or drops something
on that reading.

## How to fix correctly

Keep the status apart from the answer, and stop with the message on a status that is not the
negative one:

- `pgrep`, `git config --get`: `probe || status=$?`, then 1 is absence and anything else stops.
- A listing to be matched: `if ! names=$(probe); then` stop, then match against `$names`.
- An image or network inspect: ask the engine layer in Go, which tells "no such" apart.

A probe whose failure is only shown to the reader may print that it "could not" answer.

## What it does not see

A probe it does not name, one run through a variable (`"$OTHER_ENGINE" network ls`), one inside a
string (the tmux hook in `lib/tmux-session.bash`), and a read of `/proc`. A failure that is
captured and never printed (`if ! out=$(probe 2>&1)`), and a stand-in other than empty or zero
(`unknown`, `false`, `-1`) that is later compared as an answer: syntax shows neither. A shell
script without an extension is seen only when `sgconfig.yml` names it, which `qa/shellglobs`
enforces for `files/` and `scripts/`.

## Suppression

An `# ast-grep-ignore` comment needs an entry in the project record (`qa/record.toml`), which the
repository owner decides.
