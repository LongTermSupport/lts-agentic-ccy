# test-ccy-restart-request

The suite `scripts/test-ccy-restart-request.bash` of fedora-desktop tested the supervisor's "restart
this session" contract (`lib/restart-request.bash`): the request reader, the restart budget, the
relaunch's arguments, the launch choices a relaunch carries, the check that a restart can run with
nobody there, the launcher's own restart handler and its prompt gates, and how the launcher and the
image carry the library. Nothing here tested it before this port, so every row was MISSING and each
is a Go test in `internal/ccylaunch/restartrequest_test.go` or `restarthandler_test.go`.

| Case | The ccy test that asserts it |
| --- | --- |
| Reader: a well-formed fresh request yields the session id; an upper-case uuid is accepted | `TestRestartRequestReaderAcceptsOnlyAFreshWellFormedRequest` |
| Reader: no file, and an empty path, are status 2, not an error | same test |
| Reader: malformed JSON, a non-object, an empty file, a missing, option-shaped, trailing-text, trailing-newline or non-string session id are refused, each saying why | same test |
| Reader: a stale request, one from the future, a missing or string timestamp, an oversize file, a symlink and a directory are refused | same test |
| Reader: control characters in the reason are not echoed raw | `TestRestartRequestReasonIsNotEchoedRaw` |
| Budget: three restarts in a window pass, the fourth is refused naming the limit and recording nothing, one passes once the oldest ages out | `TestRestartBudgetStopsACrashLoop` |
| Budget: a corrupt history, a limit of 0, a non-numeric limit and an unwritable history are each an error | same test |
| Relaunch args: no args, `--continue`, `-c`, `--resume <id>`, `-r <id>`, `--resume=<id>`, a bare `--resume` are replaced by `--resume <id>` | `TestRestartRelaunchArgsKeepSettingsAndDropLaunchChoices` |
| Relaunch args: ccy settings are kept; launch choices, one-shot options, `--prompt`, a bare opening message and `--session-id` are dropped | same test |
| Relaunch args: after `--` everything is claude's, resume flags still replaced; a newline in an argument survives; a malformed session id is refused with no output | same test |
| Choice args: token, key and network become the launcher's options; no keys is `--no-ssh`; the agent sentinel is `--ssh-agent`; 443 mode and `--no-network` are carried; values with a space or newline survive | `TestRestartChoiceArgsBecomeTheLaunchersOptions` |
| Choice args: no token, a 443 state other than 0/1, a no-network state other than true/false and an empty key entry are refused | same test |
| Marker: an ordinary launch has no restart session; a restart's id is taken and removed from the environment; a mark that is not an id is refused; a restart says how to resume by hand; `ccy_restart_refuse` gives the reason and the manual resume | `TestRestartMarkerIsTakenOutOfTheEnvironment` |
| Keys: a key without a passphrase, the forwarded agent, no keys and a server restore's passphrase file open unattended; a passphrase key, an unreadable key are refused, naming the key and saying to load it into the agent | `TestRestartKeysOpenUnattendedOnlyWhenNobodyIsAsked` |
| Keys, with a real agent: a held passphrase key opens unattended, matched by fingerprint with or without the `.pub`; a key it does not hold, another unheld key beside it, and no agent are refused | same test |
| Keys: the check and the launch take one decision (`ccy_agent_forward_select`): held beside open, held beside unheld, held beside `--ssh-agent`, two held; a `.pub` that is another key's half is not trusted | same test |
| Handler: a valid request updates, execs the launcher, consumes the file, carries the session's token file, goes through ccy-teams' restart-args, is unattended with stdin closed, cleans up before the exec, keeps its budget history in its own directory | `TestRestartHandlerRelaunchesOnlyWhatItMayAndSaysWhyNot` |
| Handler: the relaunch inherits no key staging directory and no token value but keeps compose, and keeps no history in the update-check cache | same test |
| Handler: an interactive launch relaunches with the token, key, 443 mode and network chosen at the prompts; a restart of a restart carries identical arguments; a forwarded agent and `--no-network` are carried | same test |
| Handler: a key that needs a passphrase stops the restart (88) before the budget or an update, naming the key and the manual resume, spending no budget; a restore's passphrase file lets it through and only its path is handed on | `TestRestartHandlerRefusesWhatItMustAndSaysWhy` |
| Handler: no token on record, no file (status 75), a link at the request, a linked state directory, a bad file, an exhausted budget (88), an uncreatable history directory, a failed update and a failing relaunch-args builder each stop the restart as stated, and the host file behind a link is never read or removed | same test |
| Prompt gates: the launcher's parser and each prompt's own condition, lifted out, meet every prompt on an ordinary launch and none on the relaunch of an all-prompts launch | `TestRestartRelaunchMeetsNoPromptGate` |
| Wiring: sourced, listed in `CCY_LIBS`, status captured, stale request discarded, history directory and the handler's cache, the mark read and stdin closed and handed back once each, the network chain's restart branch, unattended answers, passphrase file, old-sessions migration, unattended stops | `TestRestartTheLauncherAndTheImageCarryTheLibrary` |
| Wiring: every launch-path prompt falls inside the closed-stdin window | same test |
| Image: the agent view is off and background tasks stay on | same test |

MISSING rows left: none.
