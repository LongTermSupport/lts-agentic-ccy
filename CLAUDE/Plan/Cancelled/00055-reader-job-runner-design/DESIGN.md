# Reader job runner: design

A job is one piece of untrusted text and one result schema. The runner is Go. It starts a
configured Claude Code run that reads the text, checks what comes back, and hands the caller only
the checked result. The rows that hold each promise are in [PLAN.md](PLAN.md).

## One job

1. Take the text and the name of a schema. The name is looked up in a fixed table the runner
   ships. The caller cannot supply options, prompts, tools or paths to the run. Text over a byte
   limit is refused before anything starts.
2. Make a throwaway rootless container holding an empty working directory and an empty Claude
   configuration directory.
3. Start `claude -p` in it, one new session, nothing saved, the text on standard input after fixed
   words of the runner's own, so that the text never begins the prompt.
4. Read the run's output stream as it arrives: first its report of what it loaded, then its events,
   then the result.
5. Return the checked fields, or a failure class from a closed set. The container is removed and
   confirmed gone, whatever the outcome.

`ccy`'s CI mode starts a headless Claude Code in a throwaway container and checks its tool surface
(`internal/ccylaunch/ci.go`, `toolsurface.go`). The runner may reuse the checking code. It takes
none of CI mode's container setup, permission settings or handling of the run's output.

## The container

- Its own minimal image, pinned by digest, never pulled by a job, with `claude` as entrypoint. ccy's
  session image and entrypoint are not used.
- No mount from the host, including any the engine would add from its own configuration or the
  image's declared volumes. Read-only root; the two directories are tmpfs.
- All capabilities dropped, no new privileges, the usual resource limits, no skip-permissions flag
  or variable, `--permission-mode dontAsk`.
- The engine keeps no log of the container's output, and copies in no proxy variable of the host.
- The network reaches the model service and nothing else.
- The engine command is one declared list; the runner starts no other.

## The sign-in value

A subscription setup-token, never an API key (owner's ruling). It is one made for this runner
alone, so that it can be revoked by itself. It is long-lived, which is why the container's network
and contents are held as above.

It is passed to the engine by name, never in an argument or a file, and is the only secret in the
container.

## The run's configuration

Options as `claude --help` of 2.1.358 and the public documentation list them. What each does is
to be measured before code relies on it (Task 2.1).

| Purpose                              | Setting                                                               |
| ------------------------------------ | --------------------------------------------------------------------- |
| File references stay plain text      | `CLAUDE_CODE_DISABLE_ATTACHMENTS=1`                                   |
| No project or user customisation     | `--safe-mode`, `--setting-sources` given empty                        |
| No built-in tool                     | `--tools ""`, and a deny list                                         |
| No connected server                  | `--strict-mcp-config` with no `--mcp-config`,                         |
|                                      | `CLAUDE_CODE_DISABLE_ARTIFACT=1`, `ENABLE_CLAUDEAI_MCP_SERVERS=false` |
| No skill or command                  | `--disable-slash-commands`                                            |
| Nobody answers a prompt              | `--permission-prompts none`                                           |
| One session, not saved               | `--no-session-persistence`                                            |
| Only traffic the job needs           | `CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC=1`                          |
| A fixed instruction and model        | `--system-prompt`, `--model`, no fallback model                       |
| Bounded output                       | the output token, turn and structured-output retry limits             |
| A structured result and token counts | `--json-schema`, `--output-format stream-json`                        |

No debug option is ever passed. `--bare` is not used: its help says it reads an API key only.

## Text is data

The text reaches the model as text: a part that looks like a file reference or a command opens
nothing and runs nothing. This is measured on standard input first, for file references in their
forms, a leading slash, a `!` line and words that change effort. **If any of them is acted on, no
job runs** and the design is reopened. The runner does not rewrite the text.

## What the run loaded

The report read is the program's own start event, the first top-level `system`/`init` event of the
stream, never anything inside message content. `--json-schema` adds a tool, `StructuredOutput`, so
the report is compared with an exact declared set in both directions: that one tool, and for
servers, commands, skills, plugins and agents the sets measured in Task 2.1. Any other tool call,
a permission denial, a hook or plugin event, or a missing or second report fails the job.

The report is read after the run has started, so it detects and does not prevent. What prevents is
the pinned image, the settings above and the release check: the runner refuses any release its
behaviour rows have not passed on, before the text is sent. The image carries a known managed
settings file.

## The result

- The runner decides what is valid. Fields are booleans, numbers with ranges and enumerations; a
  free string is an exception stated in the shipped schema with a length bound and a character
  class.
- Decoding is strict: exact field names, no duplicate or unknown field, bounded nesting and arrays,
  no trailing data, valid UTF-8, the whole under a size bound.
- A free string field carries content derived from the text. A caller treats every value as data:
  it never runs one, follows it as an instruction, or builds a command or a path from it. The
  runner cannot hold callers to this; its result type marks values as untrusted.
- A result holding the sign-in value is refused. This is a backstop, not the control.
- A notice about a job is written by plain code from the failure class and a job number.

## What fails a job

The runner captures both output streams up to a size limit and relays neither. A job succeeds only
when the exit status is zero, the final report states no error, a structured result is present and
every check above passed. Anything else, including a passed time, output or turn bound, stops the
run, removes the container and returns a failure class with no result field. A container that
cannot be removed is reported. At start the runner removes containers an earlier runner left.

## Remaining risk

- The text can steer the values placed in result fields within their types and bounds.
- The text can make a job fail.
- The model service sees the text.
- The host user can read the sign-in value in the engine's inspection output while the container
  exists.
- A release of Claude Code can change what an option does; a new image reruns the rows.
- Policy settings managed by an administrator still apply under `--safe-mode`.

## Token use

Each job's counts are read from the run's final report: input, cache write, cache read and output
tokens, and the number of turns. The design is complete only with the figures of one real job in
the final configuration written here.

Measured: not yet. No run is approved. Most rows run against a stand-in model service with a dummy
value and need no approval.

## Open

- Whether the reader has no tool at all, as issue 374 says, or a limited set. This design takes
  none; a tool would need its own rows.
- Whether a setup-token run needs a second host beside the model service. Measured in Task 2.1.
