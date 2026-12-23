# Plan 00031: seat viewer and estate rollout

**Status**: In Progress
**Created**: 2026-12-22
**Owner**: dev
**Priority**: Medium

## Overview

A design brief for the owner, no code. The owner wants to see every seat at a glance and to
restart and upgrade seats by one documented route. Phase 1 is this brief. Phase 2 builds the
read-only first version: an API with a web UI as its first client.

Each seat should answer five questions on one line:

1. Which machine runs it.
2. Is it `cc` (Claude Code on the host) or `ccy` (in a container).
3. Which account (the token name, never the token).
4. Is it running, stopped, or restorable.
5. Which team it belongs to.

## Data that already exists

Read from this repository's `ccy-sessions` usage text and `docs/ccy.md`; each is read-only.

| Question          | Source today                                                                                                                                                 |
| ----------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| machine           | `ccy-sessions --list` runs per machine; the machine is the machine it is run on                                                                              |
| cc or ccy         | the session name prefix (`cc-` or `ccy-`) in `ccy-sessions --list`                                                                                           |
| account           | the token column of `--list`, from the container's `ccy-token` label; a `cc` row has no container, so shows "-"; its token is in its record, not in `--list` |
| running / stopped | `--list` (tmux and the container engine)                                                                                                                     |
| restorable        | `ccy-sessions restore --check`: one line per record, `RESTORABLE` or `UNRESTORABLE <why>`                                                                    |
| team              | the record's `--teams`; the team's own `teamchat status` is the other source (named from teamchat's help, to confirm when built)                             |

Gaps: the model and the coordinator or worker role are not shown (owner's request, queued after
Plan 00030). Nothing joins the machines: each runs its own `--list`.

## First version: read only, API first

The product is the API. It runs the read-only commands above on each machine and answers one row
per seat with the five answers. The web UI is one client of that API; a TUI client comes later and
uses the same API, so no logic lives only in the web page. The first version performs no action.
Actions come later and only through documented ccy commands (such as `ccy-sessions retoken`,
`restore`, `declare` and `forget`, or `ccy-teams` to open a team), never by typing into a pane.

## Modules

The admin is expected to grow to task tracking, issue links, lifecycle control, statistics, log
aggregation and search, and direct messaging, so it is built as a core plus modules. The core owns
login, the HTTP server, the spec and the machine list; the seat view is the first module. A module
owns its part of the OpenAPI spec, its Go handlers and its front-end screens, and is compiled in
(no runtime plugin loading). A module reads another only through the API. None of the later modules
is designed here.

## Copy-command panel

Some steps need a terminal: attaching to a seat's tmux session, typing a password or an SSH key
passphrase. The UI shows the exact command and one click copies it; the user pastes it into their
own terminal. The UI never runs it, and a command never carries a secret.

## Open a team in Lightning

One click per team. ccy already does the opening: a watched team has its own Lightning instance
with its own launcher, `teamchat-<team>-lightning.desktop` (`internal/lightning/v2.go`,
`LauncherV2`), and `ccy-teams` opens a team by launching it (`internal/teams/login/v2open.go`,
`openV2Lightning`). A web page cannot run a launcher, so the first version puts the command for it
in the copy-command panel (the exact command is fixed when built); a one-click button needs the
local backend to start the launcher, which is an action and comes later.

Opening a particular room by URL: **supported by the client, not documented in its README**.
Lightning takes a `matrix:` or `https://matrix.to/#/` link from its command line and hands it to
the running instance that has the same data root
([main.cpp](https://github.com/lightning-matrix/lightning/blob/HEAD/src/main.cpp),
[SingleInstanceGuard](https://github.com/lightning-matrix/lightning/blob/HEAD/src/app/SingleInstanceGuard.cpp)),
so a link added to a team's own command should reach that team's instance. Read in the source,
not run. ccy's launcher passes no link today (`internal/lightning/lightning.go`, `execLineOf`), so
ccy would have to add it. A link opened through the desktop goes to its one default handler
instead ([data/lightning.desktop](https://github.com/lightning-matrix/lightning/blob/HEAD/data/lightning.desktop)).

## herdr

herdr is an open-source terminal multiplexer for coding agents: a single Rust binary that keeps
terminals running in a background server, shows each pane as working, blocked or idle, combines
local work and saved SSH machines in one window, and lets agents drive it by CLI and socket. Its
README says restored layouts can resume supported agent sessions but the original processes do not
survive, and mentions no web mode. Licence: Apache-2.0. Source:
<https://raw.githubusercontent.com/herdrdev/herdr/master/README.md> (project `herdrdev/herdr`).
It overlaps with ccy's own tmux sessions and restore, so adopting it would be a second owner of
session lifetime; this brief does not recommend it, only records that it exists.

## One route to restart a seat and to upgrade seats (host seats)

Documented pieces today: `ccy-sessions wind-down` (compacts every live recorded session while its
cache is warm), `ccy --rebuild=claude` (updates Claude Code in the image; `docs/ccy.md`, "Claude
Code auto-update"), `ccy-sessions retoken NAME TOKEN [--model M]` (move one seat to another account
or model and restore it), `ccy-sessions restore [--check]`. A running session never sees a newer
Claude Code, because it lives in the image.

The route, for one host seat or all of them:

1. `ccy-sessions restore --check`: every seat to be restarted shows `RESTORABLE`. Stop on any
   `UNRESTORABLE`.
2. `ccy-sessions wind-down [--team T]`: compact, leave running.
3. Upgrade Claude Code: `ccy --rebuild=claude`; a changed image needs the rebuild, then the seat's
   restart picks it up. Model choice: `ccy-sessions retoken NAME TOKEN --model M`, which closes
   the seat, rewrites its record and restores it.
4. `ccy-sessions restore`, then `ccy-sessions verify-restore`.

Not verified in this brief: the whole route run end to end (it needs tmux, which the author's review environment lacks), and one
documented command that does steps 2 to 4 for one named seat. That command is the gap below.

## What ccy lacks today

| Gap                                                                               | Issue                                                                                                            |
| --------------------------------------------------------------------------------- | ---------------------------------------------------------------------------------------------------------------- |
| clear one seat's `/goal`; send `/compact` to one named seat                       | #239 (low priority)                                                                                              |
| `declare` flips a record to restore yes                                           | #234                                                                                                             |
| a stop says the record is kept but a kill can lose it                             | #236                                                                                                             |
| stuck remote branches have no recorded next step                                  | #237                                                                                                             |
| a dialog or notice on old sessions (a record whose conversation is gone)          | none yet                                                                                                         |
| the SSH key passphrase prompt at restore: a restore asks for it with no one there | none yet; an askpass route exists (Plan 00015 suite), its behaviour at an unattended restore is not checked here |
| the seat view itself (joined across machines, model and role)                     | none yet; this plan                                                                                              |
| the token-usage JSON a seat can call, with stable fields                          | #182, branch kept unlanded                                                                                       |
| failover unit names the lists file the engine reads                               | Plan 00012 acceptance, branch kept unlanded                                                                      |
| reinstall project plugins at launch (a seat lost its project plugin on a resume)  | none yet                                                                                                         |

Seat nicknames in the list are Plan 00026 (its plan folder and code are on the unlanded branch
`ci/nickname-219`, not on `main`). The branch is to be finished and merged: the served roster
carries the nickname in every teamchat release from v0.1.67 at the latest, so it waits on no
teamchat release. What is left is Plan 00026's tmux titles and the roster lookup.

## Rollout across the estate

Read-only first, one step at a time, each step checked before the next.

1. Land this brief.
2. Build the read-only API and its web UI on one machine; compare it against `ccy-sessions --list`
   by hand.
3. Run it on every machine; the view is only a joiner of each machine's read-only output.
4. Land the missing verb (clear goal, compact one seat) and the model and role columns.
5. Make the restart and upgrade route one command per seat; run it on one seat, then one team, then
   all.
6. Only then offer actions in the view, each calling a documented verb and refusing an unknown or
   stopped seat with a named cause.

## Stack options

The shape: a Go backend serving a React and TypeScript single-page app, read-only first, bound to
localhost. Remote use comes later, behind authentication, which a web app keeps open and a desktop
program does not. Go fits because ccy's tools are Go and the backend only runs the read-only verbs
above. The owner wants a full OpenAPI spec that cannot drift from the server. Two ways, read from
each project's own pages:

| Approach          | Library                                                         | What its official page says                                                                                                                                                                                                                                                                                                          |
| ----------------- | --------------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| spec-first        | [oapi-codegen](https://github.com/oapi-codegen/oapi-codegen)    | converts an OpenAPI 3.0 or 3.1 spec to Go server boilerplate for chi, echo, gin, fiber, gorilla/mux and `net/http`; a strict mode gives typed request and response objects; driven by `//go:generate`, with `go tool` recommended to pin it. It describes no CI drift check                                                          |
| spec-first        | [ogen](https://ogen.dev/docs/intro)                             | an OpenAPI v3 generator producing a typed server (a `Handler` interface you implement) and a client, run by `go generate`; the intro page gives no benchmarks and does not describe its validation                                                                                                                                   |
| code-first        | [Huma](https://github.com/danielgtaylor/huma)                   | annotated Go input and output types give the JSON Schema and the OpenAPI document, served at `/openapi.json` and `/openapi.yaml`; works on chi or the Go 1.22+ standard mux; "documentation that can't get out of date" is stated as a goal, with no mechanism described. Writing the spec to a file is not stated on the pages read |
| TypeScript client | [Hey API openapi-ts](https://heyapi.dev/openapi-ts/get-started) | generates SDK, types and schemas from an OpenAPI spec (`npx @hey-api/openapi-ts -i <spec> -o <dir>`, or a config file); Fetch, Axios and other clients; advises pinning an exact version; no CI guidance on its page                                                                                                                 |

**Recommendation: spec-first with oapi-codegen, the spec a file in the repository, the client
generated with Hey API.** The spec is the one source. The Go side implements the generated strict
handler interface, so a spec change that the handlers do not follow fails to compile. The sync
guarantee is a blocking CI check that regenerates both the Go server code and the TypeScript client
and fails on any diff (`git diff --exit-code`), which neither project provides, so we write it.
Code-first with Huma is the close second: the spec is also true by construction, but a spec file
for the TypeScript generator needs a small export step whose existence the pages read here do not
confirm, so it stays the fallback. oapi-codegen's page states Go 1.26 as the minimum for its
generated code, and this repository is on Go 1.26. No code in this plan's first phase.

### Front end: strict, component-driven

The owner's brief: "full strict component driven", with
[ts-qa-ci](https://github.com/LongTermSupport/ts-qa-ci) (a public repository; read: its README and
`docs/cdd-rules.md`, `docs/coding-standards.md`, `docs/pipeline.md`) and the article
[Component-driven design with React, TypeScript and Storybook](https://ltscommerce.dev/articles/component-driven-design-react-typescript-storybook/).

- **From the article:** props are the design contract (variant and size are string unions, so an
  unknown value fails the build); styles come from `Record<Variant, string>` tables; components take
  no raw `className` or `style`, so a new look is a new variant, a story and a test; each named state
  is a Storybook story (`autodocs`, `argTypes`), which doubles as living documentation and as the
  anchor for visual regression; Vitest and React Testing Library cover every variant combination;
  a five-tier hierarchy (primitives, layout, composite, feature, screens) with imports only
  downward; an ESLint rule bans raw HTML elements in screen files, and a violation gets a rule
  before its fix. The article names no `tsconfig` strict flags.
- **From ts-qa-ci:** one command, `npx ts-qa`, runs five ordered phases (fast fail with oxlint and a
  config-parity guard; Prettier and ESLint `--fix`; an ESLint report pass with the CDD rules,
  markdown links and knip; `tsc --noEmit` and dependency-cruiser; Vitest, Playwright, optional
  Stryker), stopping at the first failure, and in CI any pending fix fails the gate. Rules come in
  three tiers: Tier A always on (no `eslint-disable`, `@ts-ignore`, `@ts-expect-error` or
  `@ts-nocheck`, explicit types on exported data literals, no browser globals in render, no `as`
  casts or enums), Tier B the opt-in component-driven rules, Tier C project conventions. Its own
  README says it is v0.1.0, pre-publish, being dogfooded elsewhere; the docs I read give no exact
  `tsconfig` strict flags, so "strict TypeScript" here means the Tier A rules plus `tsc --noEmit`,
  to be pinned when the front end is built.
- **Fit:** the same Defence Before Fix rule as this repository, so the front end gets the same
  gate shape as the Go side. The generated Hey API client is exempt from the style rules and
  excluded from lint, checked only by the regenerate-and-diff step.

## Authentication

Login is in the first version; there is no unauthenticated mode. The server binds to localhost by
default and still requires a login.

- **Simplest sound option:** one owner account, a server-side session, a cookie. No JWT, no
  third-party identity provider. The first start refuses to run until a password is set; there is no
  default.
- **Credential:** the password's hash (Argon2id, at least 19 MiB memory, 2 passes, 1 lane, per the
  [OWASP Password Storage Cheat Sheet](https://cheatsheetseries.owasp.org/cheatsheets/Password_Storage_Cheat_Sheet.html))
  is kept in the owner's existing secret store, the route ccy uses for its tokens, with owner-only
  file permissions. Never in the repository, never in chat, never in an issue; this plan names only
  the place.
- **Session** ([OWASP Session Management Cheat Sheet](https://cheatsheetseries.owasp.org/cheatsheets/Session_Management_Cheat_Sheet.html)):
  a random ID of at least 128 bits from a CSPRNG held server-side; cookie `__Host-` prefixed with
  `Secure`, `HttpOnly`, `SameSite=Strict`, `Path=/`, no `Domain`; a new ID at login and the old one
  destroyed; an idle and an absolute timeout, both enforced on the server; logout invalidates on the
  server; `Cache-Control: no-store` on sensitive responses. Not read: whether browsers accept a
  `Secure` cookie over plain `http://localhost`; to be tested when built.
- **CSRF** ([OWASP CSRF Prevention Cheat Sheet](https://cheatsheetseries.owasp.org/cheatsheets/Cross-Site_Request_Forgery_Prevention_Cheat_Sheet.html)):
  the first version is a read-only JSON API, so the only state-changing requests are login and
  logout. Primary defence: Go's `http.CrossOriginProtection`
  ([net/http, Go 1.25 and later](https://pkg.go.dev/net/http#CrossOriginProtection)), which rejects
  non-safe cross-origin browser requests by `Sec-Fetch-Site` and `Origin`; plus a required custom
  request header on every API call (the cheat sheet's option for API-driven sites) and `SameSite`
  as defence in depth, which the sheet says does not replace a real CSRF defence. The sheet also
  warns that XSS defeats all of them, so the front end's no-raw-HTML rule matters here.
  The `CrossOriginProtection` page was read to its first part only; its handling of trusted origins
  was not read.
- **Remote later:** the application stays bound to localhost and is reached through an SSH tunnel,
  or a TLS-terminating reverse proxy in front of it; the login and session rules above are
  unchanged and the proxy adds the transport. Opening the port directly is not an option.

## Goals

- The owner sees five answers per seat on one screen, read-only.
- One documented route restarts and upgrades a host seat.
- Each missing piece has an issue.

## Non-Goals

- No code in this plan's first phase. No actions from the view in the first version. No adoption of
  herdr. No change to token handling (Plan 00030).

## Tasks

### Phase 1: the brief

- [x] ✅ **Task 1.1**: write this brief (the five questions, data sources, read-only first version,
  herdr, restart and upgrade route, gaps, rollout).

### Phase 2: the read-only view

- [x] ✅ **Task 2.1**: the first client: the owner's feedback is API first, a web UI first and a
  TUI later.
- [ ] ⬜ **Task 2.2**: build the read-only API and web UI on one machine, test first, with the
  copy-command panel (including each team's command to open it in Lightning).
- [ ] ⬜ **Task 2.3**: run it across the estate (steps 3 to 6 above).

## Success Criteria

- [x] The owner reads the brief and picks the first client.
- [ ] The read-only view shows the five answers for every seat on every machine.
- [ ] Restarting and upgrading one named seat is one documented command.

## Delivery & Milestones

- Phase 1: the brief, delivered with this plan's merge.
