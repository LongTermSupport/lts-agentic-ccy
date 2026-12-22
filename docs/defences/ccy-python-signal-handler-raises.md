# ccy-python-signal-handler-raises

## What it flags

A Python function that raises, or exits through `sys.exit`, `exit` or `quit` (which raise
`SystemExit`), and is handed by name to `signal.signal` in the same file.

## Limits

It does not see:

- a handler that is a method, an attribute, a lambda, a variable or a name from another file;
- an installation through `from signal import signal` or `import signal as <other>`;
- a handler that raises through a function it calls.

It flags more than the hazard in two cases: a `raise` that is caught inside the handler, or sits in
a function defined inside it, and another function that shares the handler's name.

## Why

The exception is raised wherever the main thread happens to be, not where the program expects a
stop. Inside the `threading` module's own locks it leaves them broken, and the program dies of
that instead of stopping.

## How to fix correctly

Raise nothing from the handler. Have the signal wake whatever the program is waiting in: call
`signal.set_wakeup_fd` with one end of a socket pair, select on the other end beside the work, and
install the handlers before creating anything a stop must clean up.
`files/var/local/claude-yolo/lib/ssh_agent_filter.py` does this.

## Suppression

An `# ast-grep-ignore` comment needs an entry in the project record (`qa/record.toml`), which the
repository owner decides.
