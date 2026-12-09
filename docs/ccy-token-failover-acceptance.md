# Acceptance run: a live session changes token (issue 165)

The tool's logic is covered by unit tests. This run shows the real thing once, on a host with a
rootless engine, after a full deploy: a running session on a token the tool will not keep it on
is moved to the next permitted token and keeps its name, its project and its conversation; and
when no token has headroom the tool says so and leaves the session alone.

**No step reads, copies, prints or sets a credential.** Tokens are only ever named. Nothing opens
a token file.

## Making a token "unusable" without touching it

The tool's own settings do it. `--move-at 0` makes any reading count as at the move threshold, so
the session's token is moved off; `--max-usage 0` makes every token over the ceiling, so none has
headroom. Neither edits a token file or the tool's state.

What this does not show: the tool noticing a token the provider rejects (HTTP 401). That verdict
is covered by unit tests only. A live check needs a real token revoked at the provider, which is
an owner's step (a credential handled by hand), so it is not part of this run.

## Before

- A throwaway project directory and a ccy session in it, started with the sessions play's own
  declaration of a session, permitting two pool tokens, A and B, both listed as usable by
  `ccy --token-usage` (names and figures only). Open: the exact declaration the play writes is
  to be copied into this page by the first run.
- `CCY_TOKEN_FAILOVER_COOLDOWN=0` and `CCY_TOKEN_FAILOVER_JITTER=0` for the commands below, or
  expect a `COOLDOWN` line first and run again after the wait.

## Run

1. In the session, say: "remember the word PINEAPPLE". Note the session's name `S` and its token
   from `ccy-sessions --list`.
2. `_ccy-session-token-failover -n --move-at 0`. Expect `S WOULD-MOVE` naming A and B, and
   nothing changed.
3. `_ccy-session-token-failover --move-at 0`. Expect `S MOVED` naming A and B and exit 0.
4. `ccy-sessions --list`: the same name `S` and project, running. Its record's `--token` argument
   is now B.
5. Attach to `S`, ask "what word did I ask you to remember?". Expect PINEAPPLE.
6. `_ccy-session-token-failover --move-at 0 --max-usage 0`. Expect `S NO-HEADROOM` and exit 1,
   the line saying no listed token has headroom, and the session untouched: same tmux session,
   still on B.

## Pass

Every expectation above holds; exit codes are the tool's documented ones (`--help`). The result,
with the date, the release and what each step printed (names and figures, no tokens), is
recorded under Results.

## Results

None yet.
