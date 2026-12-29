# Reader job runner: design

A job is one piece of untrusted text and one result schema. The runner is Go. It starts a
configured Claude Code run that reads the text, checks what comes back, and hands the caller only
the checked result.

## One job

1. Take the text and the name of a schema the runner ships. The caller cannot supply options,
   prompts, tools or paths to the run.
2. Make a throwaway rootless container holding an empty working directory and an empty Claude
   configuration directory, with no mount from the host. It is removed after the job, whatever the
   outcome.
3. Start `claude -p` in it, one new session, nothing saved, the text on standard input.
4. Check the run's own report of what it loaded, then the result against the schema.
5. Return the checked fields, or a failure naming its class. Never the text, and never the
   model's free prose.

`ccy`'s CI mode already starts a headless Claude Code in a throwaway rootless container and
checks its tool surface (`internal/ccylaunch/ci.go`, `toolsurface.go`). The runner reuses that
machinery where it fits and takes none of CI mode's permission settings.

## The run's configuration

Options as `claude --help` of 2.1.358 lists them. What each does is taken from that help text and
is to be measured before code relies on it (Task 2.1).

| Purpose                              | Option                                         |
| ------------------------------------ | ---------------------------------------------- |
| No project or user customisation     | `--safe-mode`, `--setting-sources` given empty |
| No built-in tool                     | `--tools ""`, and a deny list by name          |
| No connected server                  | `--strict-mcp-config` with no `--mcp-config`   |
| No skill or command                  | `--disable-slash-commands`                     |
| Nobody answers a prompt              | `--permission-prompts none`                    |
| One session, not saved               | `--no-session-persistence`                     |
| A fixed instruction                  | `--system-prompt`                              |
| A structured result and token counts | `--json-schema`, `--output-format stream-json` |

`--bare` is not used: its help says it reads an API key only.

The deny list stands beside `--tools ""`, so that a release that changes what the empty list means
still denies by name.

## Text is data

- The text reaches the model as text. A part of it that looks like a file reference or a command
  opens nothing and runs nothing.
- Whether `claude -p` leaves such parts of standard input literal is not known. It is measured
  first. If it does not, the runner changes the text so that it does, and the container still
  holds nothing worth opening apart from the sign-in value.
- The sign-in value is inside the container while the job runs. No result field, log line or
  error message may carry it.

## The result

- The runner, not the model, decides what is valid: known fields only, each with a type and a
  length bound, the whole under a size bound. Anything else fails the job.
- Field values are still derived from untrusted text. A caller treats them as data: it never
  runs them, follows them as instructions, or builds a command or a path from them.
- A notice about a job is written by plain code from the job's outcome, with no model.

## What fails a job

The run reports a tool, server, command, skill or plugin that the configuration excludes; the
installed release lacks an option above; no result or one outside the schema; a time or token
bound passed. A failed job returns no result fields.

## Remaining risk

- The text can steer the values placed in result fields within their types and bounds.
- The text can make a job fail.
- The model service sees the text.
- A release of Claude Code can change what an option does. The rows of the plan run against the
  release in the image, so a change shows as a failed row only where a row looks for it.
- Policy settings managed by an administrator still apply under `--safe-mode`.

## Token use

Each job's counts are read from the run's final report: input, cache write, cache read and output
tokens, and the number of turns. The design is complete only with the figures of one real job in
the final configuration written here.

Measured: not yet. No run is approved.

## Open

- Whether the reader has no tool at all, as issue 374 says, or a limited set. This design takes
  none; a tool would need its own row for what it can reach.
- Whether `--json-schema` shows up as a tool in the run's report. Measured in Task 2.1.
