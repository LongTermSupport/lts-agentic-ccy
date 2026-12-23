# Plan 00014: not normal screen detector

**Status**: In Progress
**Created**: 2026-12-14
**Owner**: dev
**Priority**: High

## Overview

A session can sit at a Claude Code screen that is not the normal idle or working screen (an Ask
dialog, a permission prompt, a limit screen, a menu) and say nothing to anyone until a person
happens to look. ccy names such screens one at a time (`screen.KnownPrompts` and friends), so every
new Claude Code screen is a new miss. This plan inverts it: recognise the normal screens, and flag
everything else after a hold time, to the seat's coordinator, for container sessions and host
sessions alike. The case, the shape and the acceptance are in lts-agentic-ccy#188.

The classifier is one Go function in `internal/screen`, used by the live detector and by
`restore.Judge` (#21), so "normal" has one definition. The detector is a pure episode machine
(samples in, raise or clear or nothing out) behind fakes for the screen source, the clock, the bus
and the teamchat failure record, so it is unit tested without tmux or teamchat. Its first design
read (go-qa-ci, 11:13Z) found twelve points; each is answered below by the task that closes it.

## Goals

- A screen is Normal only when it matches an allow-listed signature; every other screen, including
  one nobody has seen, is Abnormal by default.
- An abnormal screen held for 3 samples over at least 60 s raises one message to the seat's
  coordinator that carries no free pane text; a return to normal clears it; reminders and a
  per-coordinator ceiling bound the volume without hiding a seat.
- A Claude Code upgrade that makes the classifier miss raises one mismatch alert, never a fleet burst.
- The usage-limit screen is its own class: an undeliverable message to a seat on it sends a notice
  naming the seat and the reset time, hands to the token failover with its wait, never relaunches.
- A failed-delivery record from teamchat (teamchat#131) triggers one immediate read of that seat's
  screen; the consumer stays off until that half lands.
- `restore.Judge` consults the same classifier, so an unknown screen is no longer read as fine.

## Non-Goals

- No relaunch, no key sent to a stuck session, no shortening of the failover wait.
- No change to teamchat itself (its half is teamchat#131).
- No new bash: all of it is Go.
- A long-held Typed input (an unsent line sitting in the box) is deferred to a follow-up issue; it
  is not a different screen, so it does not belong in `Classify`.

## Design decisions (from the first read)

01. **Excerpt (withdrawn: no screen text is sent).** Teamchat's notice verb takes closed keys only
    (cause, class, since, reset, version, count, seat), so a notice carries no excerpt of any screen,
    and `Excerpt`/`NewExcerpt` were deleted as unused. The reset time is the one pane-derived value,
    held to a closed pattern (`screen.ResetShapeText`) that teamchat pins too. What follows is the
    first design, kept as the reasoning it was: the raise carries the class and, when a golden recognises one, the dialog's own
    header line (static text). No free pane text by default; more only behind an explicit config key.
    `Excerpt` is a type constructible only through `NewExcerpt(class, pane)`, and the raise builder
    takes an `Excerpt`, never a pane. It fails closed to the class name when a line is over 120 columns,
    a run of 40 or more non-space characters appears, or any secret-shaped pattern hits. Proven by a
    corpus property test of secret-shaped strings, not one test per known pattern. The header text
    is the golden table's own stored string, never the pane's matching line, so a pane whose header
    line carries extra text after the recognised prefix leaks none of it; a test pins that with a
    secret after the prefix.
02. **Upgrade defence.** If the installed Claude Code (`screen.ClaudeCodeVersion`) is newer than the
    newest golden, or more than 3 seats on one host flip abnormal inside one window, raise ONE
    "classifier mismatch for Claude Code <version>" and hold the per-seat raises (the episodes are
    still recorded and listed in the digest). The hold ends 30 minutes after the first mismatch
    alert: per-seat raises then resume, each marked "classifier unproven for <version>", and the
    mismatch alert repeats hourly until a golden for that version lands. A test covers hold, then resume.
03. **Stalled, not unchanged.** Idle Ready never changes and stays Normal (a test pins it). The
    stalled form is Busy whose spinner or timer line has not advanced across its own window, longer
    than the abnormal hold (10 minutes, a config key), so a slow retry or a long compaction display
    is not raised after a minute; a spinner advancing every 5 minutes stays Normal in a test.
04. **Legitimate non-normal screens.** `Classify` precedence is: ended line (class Ended, never
    raised as stuck), known launcher prompt (class LauncherPrompt, named, raised only after a longer hold),
    conversation picker, usage limit, then box state. A pane younger than the start-up grace read
    from the registry record is Starting and is not raised. A person at the seat is read from client
    activity, not from `session_attached` (an owner's terminal left attached for hours would hide
    the very case in #188): raises are suppressed only while a client attached to that session has
    been active in the last 2 minutes (tmux `client_activity`), or the pane is the active pane of the
    active window of a recently active client; the hold restarts when that ends. A test with an
    attached but idle client must raise.
05. **Typed held long** is deferred (above) to lts-agentic-ccy#189.
06. **Restarts.** Episodes and the ceiling's counters are persisted in the registry directory; a
    supervisor restart, reboot or upgrade resumes them, and a missing state file gives one full window
    of start-up grace.
07. **Hysteresis.** Clear after 2 consecutive normal samples. Sample interval 20 s, a config key;
    raise latency is the hold plus one interval.
08. **Digest.** The ceiling folds surplus raises into one digest that still lists every seat and its
    class, names only; a test with 8 seats.
09. **Target.** The seat's coordinator; when the stuck seat is the coordinator, or none exists, the
    quiet report in the reports room. Tested.
10. **Unreadable pane.** A pane that cannot be read counts as a missed sample and escalates after 3
    misses as its own class (Unreadable). The detector writes a heartbeat stamp each cycle; the
    sessions listing shows a stale stamp, so something watches the detector.
11. **Delivery record.** teamchat#131 is not built: the consumer is built against a fake of the
    agreed record (v, team, seat, reason bounced or no-receipt, at_ms, item), reads it through the
    verb `teamchat failures --since <ms> [--team T] --all-members` run from a plain host process,
    and is off by default until that half lands. The contract is written into teamchat#131 as the
    requested shape, so the two sides agree. Consumer rules, each with a test: `at_ms` is the write
    time, so it re-reads with `since = last_seen - 60 s` and dedupes by (item, seat); it passes
    `--team` and refuses a record with `v` other than 1 loudly; the record's full seat ID maps to a
    ccy session through the registry, and a seat it cannot map is logged and ignored, never
    guessed (an LXC guest's seat is such a case until #129, its store not being on the host); the
    verb call has a timeout and exit 3 means partial data, so a hung verb is one missed cycle and
    never a stuck detector; the verb is called once per sample cycle, no streaming.
12. **State coverage.** An exhaustive-switch lint on `screen.State` (the switches already list all
    four values) plus a counter file recording the class and Claude Code version of each
    Abnormal-by-default screen, never its content, so it can be named later.

Defence Before Fix detectors, red first: (a) an analyzer that forbids string matching on pane text
outside `internal/screen` (the named-one-at-a-time regression behind #14, #50, #56, #152) and
refuses any read of teamchat's state directories, so the verb stays the only interface, swept
over the repository before it is made blocking; (b) the `Excerpt` type; (c) the fleet-flip rule in
point 2.

## Tasks

### Phase 1: Classifier

- [x] ✅ **Task 1.1**: Goldens (ask dialog, permission prompt, limit screen, with the existing idle,
  working and picker captures) and the failing tests first.
- [x] ✅ **Task 1.2**: `screen.Classify(pane) Class` with Abnormal as the default and the precedence
  of point 4; the exhaustive-switch lint of point 12.
- [x] ✅ **Task 1.3**: Usage-limit reset parse, an explicit unknown when the screen does not say.
- [x] ✅ **Task 1.4**: The analyzer (a): red on the defect, swept, then blocking in QA.

### Phase 2: Excerpt and episode machine

- [x] ✅ **Task 2.1**: `Excerpt` and `NewExcerpt` (point 1) with the corpus property test.
- [x] ✅ **Task 2.2**: Pure episode machine: 3 samples over 60 s, 20 s interval, hysteresis of 2,
  stalled-Busy, one raise per episode, reminders at 15 min then hourly (max 4), start-up grace,
  persistence, the attached-client suppression, the unreadable-pane miss count.
- [x] ✅ **Task 2.3**: Per-coordinator ceiling and digest listing every seat; the fleet-flip and
  version-mismatch hold (points 2 and 8).

### Phase 3: Raise and read

- [x] ✅ **Task 3.1**: Message format, routing and delivery through a `Bus` interface with the
  target fallback of point 9, tested with a fake bus. The sender is a teamchat fact, not a message
  as the watched seat (the coordinator's ruling: a hung container or a dead seat has no identity to
  send as): the production `Bus` is a host-side teamchat verb that posts a NOTICE about a seat to
  its coordinator, which teamchat resolves from the roster. That verb is asked of the teamchat
  owner and is built as a sibling of teamchat#131; the registry seat adapter and the command wait
  for its shape.
- [x] ✅ **Task 3.2**: Readers: the host-side tmux `capture-pane` poll driven by the registry (a
  container seat's window is a host pane too), plus the supervisor's own pty read where one wraps a
  session; the heartbeat stamp. Built: the tmux reader, the sampler, the heartbeat stamp, the
  `TeamchatBus` for the proposed `teamchat notice` verb (teamchat#132), the seat source (a seat per
  team of a session, so each team's coordinator hears of a stuck seat once; a session on no
  teamchat team is not watched), the placer that reads a session's team and seat handle from its
  record and membership, and persistence of episodes and the router's counters (a version-checked
  state file), the command (`--once`, `--feed-team`, feed off unless a team is named) and its user
  service, installed by `ccy-sessions screen-watch enable|disable|status` through the one
  installer (`internal/userunit`) the token failover now shares. Two behaviours are pinned by
  tests: a seat whose team or start time cannot be read stays watched, on the seats last read,
  until its session leaves tmux (a read that failed is never taken for a seat that left); and
  verify-restore reports a pane that has drawn no prompt yet (a banner only, or still resuming)
  as waiting, which `--wait` polls past. Decisions from the independent read: `enable` restarts a
  running unit it rewrote (a new binary with unchanged unit text needs `enable` again or a
  restart) and refuses when the binary is not installed; `enable` restarts a running unit every
  time, so a new binary takes effect; a state file that is there and cannot be used (not JSON,
  another layout) exits 78, which the unit does not restart, the unit stays failed for
  `screen-watch status`, and each team the seats sit on is sent a `detector-down` notice (a kind
  teamchat's notice verb has to accept); a read that failed is tried three times and exits 1, which
  the unit restarts (a read that keeps failing, a permission fault, restarts every 30 s with no
  notice, and only the journal says so: a rare fault, accepted); the notice is one `why` code,
  `state-unusable`, from teamchat's closed set; nothing reads the heartbeat file yet; a session's placement is read at most
  once in five minutes. The failed-delivery feed is `--feed`, one feed per team the host's seats sit on; the
  unit's `ExecStart` carries `--feed` in the change that lands once `teamchat failures` ships
  (teamchat#131), because a feed switched on before then fails every cycle. That unit change is
  `screen-watch enable --feed` (the feed is the host's to ask for, and `enable --feed` refuses where
  teamchat has no `failures` verb), landed in 174ab7204 and released as 0.1.51. The landing of the
  rest is 2685639. Still owed outside this task: `enable` refuses without `teamchat notice`
  (teamchat#132), so the detector cannot yet be turned on.
- [x] ✅ **Task 3.3**: Limit-screen notice and failover hand-off; the failed-delivery consumer of
  point 11, behind its off-by-default switch. Built: the consumer's poll, bounded against a forged
  time, another team's records and a bad line; the loop polls it when one is set (nil while off) and
  a failed delivery to a seat on a not-normal screen raises on that sample, without the hold. The
  command's switch that turns the feed on is `--feed`, carried by the unit through
  `screen-watch enable --feed` (0.1.51); it stays off unless a host asks for it.

### Phase 4: Wire in and release

- [x] ✅ **Task 4.1**: `restore.Settled` holds a `Judge` verdict of OK to the normal-screen
  standard (closes #21): an Abnormal screen reads WAITING-AT-PROMPT, a usage-limit screen likewise,
  a blank pane stays as it was. `verify-restore` uses it; `Judge` itself is left alone, because
  set-going polls a launch still drawing and treats a screen that never draws as a fault. The
  fixture panes that stood for a running session are the shared `screentest.Ready`.
- [x] ✅ **Task 4.2**: Docs and changelog; launcher and container versions bump together if image
  paths change (they do not: no image path changed); the gate runs in CI, the local gate cannot run.
- [x] ✅ **Task 4.3**: Independent review of the branch, findings fixed on the topic, then the signed
  landing merge, CI green, main moved. Landed as 2685639 (all 16 checks green), released in 0.1.31.

## Success Criteria

- [ ] Every acceptance item in #188 and in its two comments passes in a test; the end-to-end
  open-a-dialog check is run on a container session and on a host session after the release is deployed.
- [x] An unknown screen is Abnormal, an idle Ready screen stays Normal, both proven by tests
  (`TestClassifyAScreenNobodyHasSeenIsAbnormal`, `TestAnIdleReadyScreenNeverRaises`).
- [x] No raise carries free pane text. Stronger than the first wording (design decision 01): there
  is no config key, a notice carries closed keys only, and
  `TestAStuckSeatIsOneNoticeOfTheKeysTheVerbTakesAndNothingFromTheScreen` pins it.
- [x] The full gate is green and coverage holds at or above the repository's floor (the gate on
  0.1.51's head passed every static stage, and the landing merge commits were green in CI).

## Delivery & Milestones

- Issue: lts-agentic-ccy#188. Extraction requests from the extraction seats come before this work.
