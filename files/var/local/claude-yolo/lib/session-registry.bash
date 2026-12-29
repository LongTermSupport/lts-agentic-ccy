#!/bin/bash
# CCY session registry: one file per live session, so a reboot can be undone.
#
# WHY: a ccy session runs inside tmux on CCY's own server (lib/tmux-session.bash), which
# saves it from a dying terminal but not from a reboot — the server goes down with the
# machine and nothing knew what was running. This library is that knowledge. A record is
# written when a session STARTS and removed when its command RETURNS; a session that is
# killed — by a reboot, a power cut, a `kill-session` — never reaches the removal, so a
# record still present at boot means exactly "this was running when the machine went down".
# No shutdown hook, no timing assumption, and an unclean power loss is handled by the same
# rule as a clean reboot.
#
# WHERE: ~/.local/state/ccy/sessions/<session-name> (XDG_STATE_HOME honoured, CCY_STATE_DIR
# overrides for tests). The registry belongs to the TOOL, not to this repository's
# provisioning state under $XDG_STATE_HOME/fedora-desktop: it is written by the ccy and cc
# launchers, read by ccy-sessions, and means the same thing on a machine that installed ccy
# by other means. That is a decision, recorded in Plan 00135.
#
# FORMAT: one field per line, `key=value`, header line first, `arg=` repeated in order.
# Read with `read -r`, never sourced — a state file is data, not code — and a value that
# cannot be one line (a newline inside an argument) is refused at write time rather than
# written as two lines that read back as something else. `compose=` is optional: how the
# project's compose services stood when the session started (CCY_REGISTRY_COMPOSE_OUTCOMES),
# which a restore replays as --compose. A record without it is read as having no answer, so
# the header stays at 1; a ccy older than the key refuses a record that has it, by name.
# `fresh-if-no-conversation=yes` is optional too, and written only by provisioning, into a
# record for a session that has never run: with no conversation recorded, the boot's restore
# starts it fresh instead of refusing it (Plan 00135 Phase 13). Every rewrite keeps it.
#
# WHAT IS REPLAYED: the arguments a restore starts the launcher with are the ORIGINAL ones
# with the one-shot set removed. `--prevent` writes `never` into the project's
# allowed-hostnames file and would switch ccy off for the project being restored; `--rebuild`
# would rebuild the image every boot; `--prompt` and a bare first message would re-send a
# stale instruction. The set is enumerated in ccy_registry_replay_args and tested in
# scripts/test-ccy-session-registry.bash; anything after `--` is claude's and is kept
# verbatim. `--no-restore` is the opt-out: it is consumed here and the launcher never sees it.
#
# Requires print_error (common-pure.bash, always loaded first). The restore itself is
# `ccy-sessions restore` (src-go/internal/sessions/restore.go).

CCY_REGISTRY_HEADER="ccy-session-record 1"

# How a session's compose services stood, as its record's compose= value:
#   started   ccy ran `up -d` for this session (asked, or --compose start)
#   declined  the answer was no (asked, or --compose skip)
#   running   they were running already, so nothing was asked
CCY_REGISTRY_COMPOSE_OUTCOMES=(started declined running)

# _ccy_registry_compose_outcome_ok <outcome> — whether it is one of the three.
_ccy_registry_compose_outcome_ok() {
    _ccy_registry_listed "${1-}" "${CCY_REGISTRY_COMPOSE_OUTCOMES[@]}"
}

# ccy_registry_dir — the registry directory, printed. A relative state home is refused for
# the reason helpers/play_ledger/ledger.py refuses one: the location would then depend on
# the cwd of whoever launched, and a restore would read an empty directory and report success.
ccy_registry_dir() {
    local base
    if [[ -n "${CCY_STATE_DIR:-}" ]]; then
        base="$CCY_STATE_DIR"
    else
        local state_home="${XDG_STATE_HOME:-}"
        if [[ -n "$state_home" && "$state_home" != /* ]]; then
            print_error "XDG_STATE_HOME='$state_home' is not absolute, so the session registry's location would depend on the current directory."
            return 1
        fi
        base="${state_home:-$HOME/.local/state}/ccy"
    fi
    if [[ "$base" != /* ]]; then
        print_error "session registry base '$base' is not an absolute path."
        return 1
    fi
    printf '%s/sessions\n' "$base"
}

# ccy_registry_wants_restore [args...] — false when `--no-restore` appears among the
# launcher's own arguments (before any `--`; after it every word is claude's), and for an
# opencode session (--opencode or -oc, Plan 00215), which has no Claude conversation to resume.
ccy_registry_wants_restore() {
    local arg
    for arg in "$@"; do
        [[ "$arg" == "--" ]] && return 0
        [[ "$arg" == "--no-restore" || "$arg" == "--opencode" || "$arg" == "-oc" ]] && return 1
    done
    return 0
}

# ccy_registry_launch_args [args...] — the argv the launcher is actually run with: the
# original with `--no-restore` removed (before `--` only), one per line, nothing else touched.
ccy_registry_launch_args() {
    local arg after_dd=false
    for arg in "$@"; do
        if [[ "$after_dd" == false ]]; then
            [[ "$arg" == "--" ]] && after_dd=true
            [[ "$arg" == "--no-restore" ]] && continue
        fi
        printf '%s\n' "$arg"
    done
}

# ccy_registry_replay_args <prefix> [args...] — the arguments a restore replays, one per
# line. PURE. For prefix `ccy` the one-shot set is removed; any other launcher (cc) forwards
# everything to claude, so ccy's flags mean nothing there and every flag is kept — but a
# bare opening instruction is as stale on a cc replay as on a ccy one, and is dropped by
# the same rule.
#
# The parser this mirrors is the launcher's own flat loop: a value-taking flag consumes the
# NEXT word whatever it is, `--` ends ccy's options. Three groups:
#   dropped, no value   modes that exit without a session, one-run switches, --ssh-agent
#                       (the agent socket is a different path after a reboot), the opt-out,
#                       and --fresh and --rebind (one seated launch's choice of conversation)
#   dropped, with value --update-token, --export-token, --connect, --disconnect, --prompt,
#                       --run-for, --until (a deadline is absolute: a replay would restart or
#                       miss it; a supervisor-requested relaunch carries it in the environment),
#                       --compose (the record's compose= is what a restore replays, so a
#                       replayed flag would say it twice, and differently once answered)
#   kept, with value    --token, --ssh-key, --network, --engine, --max-age, --teams (a
#                       session comes back in the same agent team bus seats; --teams=<list>
#                       is kept as one word)
# A word that is not a flag is a first message to claude — stale on replay — unless it
# follows a flag ccy does not know, when it is that flag's value (`--model opus`).
#
# The groups are the one list; scripts/test-ccy-session-registry.bash derives the
# launcher's flags from its parser and fails on any flag in none of them. --help, --version,
# -h, -v and the Go front's own flags (--build-lock, --read-launch-config, --check-token,
# --check-network, --claude-versions, --list-containers, --stop-containers, --remove-network, --stop,
# --secret-screen, --checkout-file, --checkout-files, --private-mounts, --compact-window,
# --network-policy-file, --image-exists, --list-unattended)
# exit before a session exists, so they never reach a record; they are listed so the
# population is complete.
CCY_REGISTRY_DROP_FLAGS=(--rebuild --create-token --list-tokens --token-usage --custom --custom-docker --top
    --prevent --debug --headless --disable-custom-docker --ssh-agent --no-restore --list-containers --stop-containers
    --help --version -h -v --build-lock --read-launch-config --write-launch-config --launch-network --check-token --check-network --claude-versions --remove-network --stop --secret-screen --checkout-file --checkout-files --private-mounts --compact-window --network-policy-file --image-exists --list-unattended --fresh --rebind)
CCY_REGISTRY_DROP_VALUE_FLAGS=(--update-token --export-token --connect --disconnect --prompt --run-for --until --compose)
CCY_REGISTRY_KEEP_VALUE_FLAGS=(--token --ssh-key --ssh-alias --network --engine --max-age --teams)
CCY_REGISTRY_KEEP_FLAGS=(--no-ssh --github-443 --no-network --supervise --no-supervise --no-bus --opencode -oc --code-mode)

# ccy_registry_flag_class <word> — drop, drop-value, keep-value, keep, or unknown.
ccy_registry_flag_class() {
    local word="${1?ccy_registry_flag_class requires a word}"
    case "$word" in
    --rebuild=* | --update-token=*)
        printf 'drop\n'
        ;;
    --teams=*)
        printf 'keep\n'
        ;;
    *)
        if _ccy_registry_listed "$word" "${CCY_REGISTRY_DROP_FLAGS[@]}"; then
            printf 'drop\n'
        elif _ccy_registry_listed "$word" "${CCY_REGISTRY_DROP_VALUE_FLAGS[@]}"; then
            printf 'drop-value\n'
        elif _ccy_registry_listed "$word" "${CCY_REGISTRY_KEEP_VALUE_FLAGS[@]}"; then
            printf 'keep-value\n'
        elif _ccy_registry_listed "$word" "${CCY_REGISTRY_KEEP_FLAGS[@]}"; then
            printf 'keep\n'
        else
            printf 'unknown\n'
        fi
        ;;
    esac
}

# _ccy_registry_listed <word> [members...] — whether the word is one of the members.
_ccy_registry_listed() {
    local word="$1" member
    shift
    for member in "$@"; do
        [[ "$member" == "$word" ]] && return 0
    done
    return 1
}

# ccy_registry_code_mode_launch <array-name> — put --code-mode first in the launch arguments of
# the named array when the environment enables Code Mode and the arguments before any `--` do not
# already ask for it. A session started in Code Mode resumes only with it on (issue 152), and a
# restore starts the launcher in an environment of its own, so the choice travels as an argument:
# the pane's command takes its arguments from this array, and so does the record.
ccy_registry_code_mode_launch() {
    local -n launch_args="${1:?ccy_registry_code_mode_launch requires an array name}"
    local word
    [[ "${CLAUDE_CODE_EXPERIMENTAL_CODE_MODE:-}" == 1 ]] || return 0
    for word in ${launch_args[@]+"${launch_args[@]}"}; do
        [[ "$word" != -- ]] || break
        [[ "$word" != --code-mode ]] || return 0
    done
    launch_args=(--code-mode ${launch_args[@]+"${launch_args[@]}"})
}

ccy_registry_replay_args() {
    local prefix="${1:?ccy_registry_replay_args requires a prefix}"
    shift
    local arg after_dd=false drop_next=false keep_next=false value_slot=false
    for arg in "$@"; do
        if [[ "$after_dd" == true ]]; then
            printf '%s\n' "$arg"
            continue
        fi
        if [[ "$arg" == "--" ]]; then
            after_dd=true
            printf '%s\n' "$arg"
            continue
        fi
        if [[ "$prefix" != "ccy" ]]; then
            case "$arg" in
            -*)
                value_slot=true
                printf '%s\n' "$arg"
                ;;
            *)
                if [[ "$value_slot" == true ]]; then
                    printf '%s\n' "$arg"
                fi
                value_slot=false
                ;;
            esac
            continue
        fi
        if [[ "$drop_next" == true ]]; then
            drop_next=false
            continue
        fi
        if [[ "$keep_next" == true ]]; then
            keep_next=false
            printf '%s\n' "$arg"
            continue
        fi
        case "$(ccy_registry_flag_class "$arg")" in
        drop)
            value_slot=false
            ;;
        drop-value)
            drop_next=true
            value_slot=false
            ;;
        keep-value)
            keep_next=true
            value_slot=false
            printf '%s\n' "$arg"
            ;;
        keep)
            value_slot=false
            printf '%s\n' "$arg"
            ;;
        *)
            if [[ "$arg" == -* ]]; then
                value_slot=true
                printf '%s\n' "$arg"
            else
                if [[ "$value_slot" == true ]]; then
                    printf '%s\n' "$arg"
                fi
                value_slot=false
            fi
            ;;
        esac
    done
}

# ccy_registry_write [--compose <outcome>] [--fresh <yes|"">] <name> <dir> <launcher> <prefix>
# <yes|no> [replay-args...] — write (or replace) the record for a session. Private to the user,
# written whole then moved into place, so a reader never sees half a record. Every rewrite of an
# existing record passes its REC_COMPOSE and REC_FRESH back, or they are lost. --fresh yes is
# fresh-if-no-conversation=yes, which provisioning writes (Plan 00135 Phase 13).
ccy_registry_write() {
    local compose="" fresh=""
    # An option with no value after it is not taken as one: no ${2?}, which would end the shell.
    while [[ $# -ge 2 && ("$1" == --compose || "$1" == --fresh) ]]; do
        printf -v "${1#--}" '%s' "$2"
        shift 2
    done
    if [[ -n "$compose" ]] && ! _ccy_registry_compose_outcome_ok "$compose"; then
        print_error "session record: compose outcome '$compose' is not one of ${CCY_REGISTRY_COMPOSE_OUTCOMES[*]}; the record was not written."
        return 1
    fi
    local name="${1:?ccy_registry_write requires a session name}"
    local dir="${2:?ccy_registry_write requires a directory}"
    local launcher="${3:?ccy_registry_write requires a launcher path}"
    local prefix="${4:?ccy_registry_write requires a prefix}"
    local restore="${5:?ccy_registry_write requires yes or no}"
    shift 5
    local regdir path tmp arg
    if [[ "$restore" != yes && "$restore" != no || "$fresh" != "" && "$fresh" != yes ]]; then
        print_error "session record for '$name' was not written: it has restore='$restore' (yes or no) or --fresh='$fresh' (yes or empty)."
        return 1
    fi
    if [[ "$name" == */* ]]; then
        print_error "session record name '$name' contains a slash and cannot name a file."
        return 1
    fi
    for arg in "$name" "$dir" "$launcher" "$prefix" "$@"; do
        if [[ "$arg" == *$'\n'* ]]; then
            print_error "session record for '$name' cannot hold a value containing a newline; the record was not written."
            return 1
        fi
    done
    regdir=$(ccy_registry_dir) || return 1
    (umask 077 && mkdir -p "$regdir") || {
        print_error "could not create the session registry at $regdir"
        return 1
    }
    path="$regdir/$name"
    # mktemp: an exclusive create under a random name; the .tmp. infix keeps it out of listings.
    if ! tmp=$(mktemp -- "$path.tmp.XXXXXXXXXX") || ! (
        umask 077
        {
            printf '%s\n' "$CCY_REGISTRY_HEADER"
            printf 'name=%s\n' "$name"
            printf 'dir=%s\n' "$dir"
            printf 'launcher=%s\n' "$launcher"
            printf 'prefix=%s\n' "$prefix"
            printf 'restore=%s\n' "$restore"
            [[ -z "$compose" ]] || printf 'compose=%s\n' "$compose"
            [[ -z "$fresh" ]] || printf 'fresh-if-no-conversation=yes\n'
            for arg in "$@"; do
                printf 'arg=%s\n' "$arg"
            done
        } >"$tmp"
    ) || ! mv -f -- "$tmp" "$path"; then
        rm -f -- "$tmp"
        print_error "could not write the session record and move it into place at $path"
        return 1
    fi
}

# _ccy_registry_args_without_network <out-array> <network> [args...] — fill the named array
# with the ccy replay args, every `--network <network>` pair removed, walked the way
# ccy_registry_replay_args walks them: a value-taking flag consumes the next word, and after
# `--` every word is claude's. An array, not printed lines, so an empty argument survives.
_ccy_registry_args_without_network() {
    local -n _ccy_kept_out="$1"
    local network="$2"
    shift 2
    local after_dd=false
    _ccy_kept_out=()
    while [[ $# -gt 0 ]]; do
        if [[ "$after_dd" == true ]]; then
            _ccy_kept_out+=("$1")
            shift
            continue
        fi
        if [[ "$1" == "--" ]]; then
            after_dd=true
        elif [[ "$1" == "--network" && $# -ge 2 && "$2" == "$network" ]]; then
            shift 2
            continue
        else
            case "$(ccy_registry_flag_class "$1")" in
            keep-value | drop-value)
                if [[ $# -ge 2 ]]; then
                    _ccy_kept_out+=("$1" "$2")
                    shift 2
                    continue
                fi
                ;;
            esac
        fi
        _ccy_kept_out+=("$1")
        shift
    done
}

# ccy_registry_forget_network <dir> <network> [--check] — take `--network <network>` out of
# every ccy record for <dir>, so a restore after a reboot does not rejoin a network
# `ccy --disconnect` was asked to drop. Prints one line per record changed; with --check it
# changes nothing and prints the names of the records that would change. A record that
# cannot be read may name the network too, so it fails the call, after every other record
# has been handled. The rewrite goes through ccy_registry_write (whole, then moved into
# place). A record that is gone by the time it would be rewritten belongs to a session that
# ended meanwhile, and is not written back. A session that ends in the instant between that
# check and the move still gets its record back, and the next restore would start it again.
ccy_registry_forget_network() {
    local dir="${1:?ccy_registry_forget_network requires a directory}"
    local network="${2:?ccy_registry_forget_network requires a network}"
    local check=false regdir file failures=0
    local -a kept=()
    [[ "${3:-}" == "--check" ]] && check=true
    regdir=$(ccy_registry_dir) || return 1
    [[ -e "$regdir" ]] || return 0
    if [[ ! (-d "$regdir" && -r "$regdir" && -x "$regdir") ]]; then
        print_error "the session registry $regdir is not a readable directory, so its restore records cannot be checked for $network."
        return 1
    fi
    for file in "$regdir"/*; do
        [[ -e "$file" ]] || continue
        [[ "$file" == *.tmp.* ]] && continue
        if ! ccy_registry_read "$file"; then
            print_error "the restore record $file could not be read, so whether it rejoins $network is unknown."
            failures=$((failures + 1))
            continue
        fi
        [[ "$REC_PREFIX" == "ccy" && "$REC_DIR" == "$dir" ]] || continue
        _ccy_registry_args_without_network kept "$network" "${REC_ARGS[@]}"
        # Only whole pairs are removed, so a record that names the network comes back shorter.
        [[ ${#kept[@]} -ne ${#REC_ARGS[@]} ]] || continue
        if [[ "$check" == true ]]; then
            printf '%s\n' "$REC_NAME"
            continue
        fi
        [[ -e "$file" ]] || continue
        if ! ccy_registry_write --compose "$REC_COMPOSE" --fresh "$REC_FRESH" "$REC_NAME" "$REC_DIR" "$REC_LAUNCHER" "$REC_PREFIX" "$REC_RESTORE" "${kept[@]}"; then
            failures=$((failures + 1))
            continue
        fi
        printf 'Removed --network %s from the restore record of session %s.\n' "$network" "$REC_NAME"
    done
    [[ "$failures" -eq 0 ]]
}

# _ccy_registry_args_with_ssh_key <out-array> <key> [args...] — fill the named array with the
# ccy replay args plus `--ssh-key <key>`, put before any `--`, and return 0. Return 1, the
# array empty, when the args need no key: they already make the SSH choice (--ssh-key,
# --no-ssh), or they make no launch choice at all (no --token, --network or --no-network)
# and so are replayed through Quick Launch, whose saved configuration holds the key. An
# --ssh-key there would switch Quick Launch off and bring the token and network prompts back.
# Walked as ccy_registry_replay_args walks: a value-taking flag consumes the next word, and
# after `--` every word is claude's.
_ccy_registry_args_with_ssh_key() {
    local -n _ccy_with_key_out="$1"
    local key="$2"
    shift 2
    local -a args=("$@")
    local i end=${#args[@]} skips_quick_launch=false
    _ccy_with_key_out=()
    for ((i = 0; i < ${#args[@]}; i++)); do
        case "${args[i]}" in
        --)
            end=$i
            break
            ;;
        --ssh-key | --no-ssh) return 1 ;;
        --token | --network | --no-network) skips_quick_launch=true ;;
        esac
        case "$(ccy_registry_flag_class "${args[i]}")" in
        keep-value | drop-value) i=$((i + 1)) ;;
        esac
    done
    [[ "$skips_quick_launch" == true ]] || return 1
    _ccy_with_key_out=("${args[@]:0:end}" --ssh-key "$key" "${args[@]:end}")
}

# ccy_registry_record_ssh_key <name> <key> — add the SSH key chosen at ccy's key prompt to
# session <name>'s record, so its restore after a reboot starts with --ssh-key and never
# waits at that prompt with nobody there (fedora-desktop#69). The launcher calls it once the
# key is chosen. Only a ccy record whose arguments skip Quick Launch takes it; see
# _ccy_registry_args_with_ssh_key for why the others do not need it. No record (a session ccy
# did not start under tmux) is nothing to do; a record that cannot be read or rewritten is a
# failure. The rewrite goes through ccy_registry_write (whole, then moved into place).
ccy_registry_record_ssh_key() {
    local name="${1:?ccy_registry_record_ssh_key requires a session name}"
    local key="${2:?ccy_registry_record_ssh_key requires a key}"
    local regdir file
    local -a with_key=()
    regdir=$(ccy_registry_dir) || return 1
    file="$regdir/$name"
    [[ -e "$file" ]] || return 0
    if ! ccy_registry_read "$file"; then
        print_error "the restore record of session $name could not be read, so the SSH key chosen for it cannot be recorded."
        return 1
    fi
    [[ "$REC_PREFIX" == "ccy" ]] || return 0
    _ccy_registry_args_with_ssh_key with_key "$key" "${REC_ARGS[@]}" || return 0
    ccy_registry_write --compose "$REC_COMPOSE" --fresh "$REC_FRESH" "$REC_NAME" "$REC_DIR" "$REC_LAUNCHER" "$REC_PREFIX" "$REC_RESTORE" "${with_key[@]}" || return 1
    printf 'Recorded --ssh-key %s for session %s: a restore after a reboot uses it without asking.\n' \
        "$key" "$name" >&2
}

# ccy_registry_record_compose <name> <outcome> — put how the project's compose services stood
# (CCY_REGISTRY_COMPOSE_OUTCOMES) into session <name>'s record, so its restore after a reboot
# starts with --compose and never waits at the compose question with nobody there
# (fedora-desktop#87). The launcher calls it once the network and compose decisions are made.
# No record (a session ccy did not start under tmux) is nothing to do; a record that cannot be
# read or rewritten is a failure. The rewrite goes through ccy_registry_write.
ccy_registry_record_compose() {
    local name="${1:?ccy_registry_record_compose requires a session name}"
    local outcome="${2:?ccy_registry_record_compose requires an outcome}"
    local regdir file
    if ! _ccy_registry_compose_outcome_ok "$outcome"; then
        print_error "compose outcome '$outcome' is not one of ${CCY_REGISTRY_COMPOSE_OUTCOMES[*]}; nothing recorded for session $name."
        return 1
    fi
    regdir=$(ccy_registry_dir) || return 1
    file="$regdir/$name"
    [[ -e "$file" ]] || return 0
    if ! ccy_registry_read "$file"; then
        print_error "the restore record of session $name could not be read, so how its compose services stood cannot be recorded."
        return 1
    fi
    ccy_registry_write --compose "$outcome" --fresh "$REC_FRESH" "$REC_NAME" "$REC_DIR" "$REC_LAUNCHER" "$REC_PREFIX" "$REC_RESTORE" "${REC_ARGS[@]}" || return 1
    printf 'Recorded compose=%s for session %s: a restore after a reboot answers the compose question the same way.\n' \
        "$outcome" "$name" >&2
}

# ccy_registry_remove <name> — delete a session's record. An absent record is not an error:
# the session may have been started before the registry existed.
ccy_registry_remove() {
    local name="${1:?ccy_registry_remove requires a session name}" regdir
    regdir=$(ccy_registry_dir) || return 1
    rm -f -- "$regdir/$name"
}

# ccy_registry_read <file> — parse a record into REC_NAME, REC_DIR, REC_LAUNCHER,
# REC_PREFIX, REC_RESTORE, REC_COMPOSE (empty when the record has none), REC_FRESH (yes for
# fresh-if-no-conversation=yes, else empty) and the REC_ARGS array. Strict: a wrong header, an
# unknown key, an unknown compose outcome, a fresh mark other than yes or a missing
# field is a rejection, never a guess — a guessed record starts the wrong thing in the wrong
# place.
ccy_registry_read() {
    local file="${1:?ccy_registry_read requires a record path}" line key value first=true record_lines=()
    REC_NAME="" REC_DIR="" REC_LAUNCHER="" REC_PREFIX="" REC_RESTORE="" REC_COMPOSE="" REC_FRESH=""
    REC_ARGS=()
    if [[ ! -r "$file" ]] || ! mapfile -t record_lines <"$file"; then
        print_error "session record $file cannot be read."
        return 1
    fi
    for line in "${record_lines[@]}"; do
        if [[ "$first" == true ]]; then
            first=false
            if [[ "$line" != "$CCY_REGISTRY_HEADER" ]]; then
                print_error "session record $file does not start with '$CCY_REGISTRY_HEADER' and is not read."
                return 1
            fi
            continue
        fi
        [[ -n "$line" ]] || continue
        if [[ "$line" != *=* ]]; then
            print_error "session record $file has a line without '=': $line"
            return 1
        fi
        key="${line%%=*}"
        value="${line#*=}"
        case "$key" in
        name) REC_NAME="$value" ;;
        dir) REC_DIR="$value" ;;
        launcher) REC_LAUNCHER="$value" ;;
        prefix) REC_PREFIX="$value" ;;
        restore) REC_RESTORE="$value" ;;
        compose)
            if ! _ccy_registry_compose_outcome_ok "$value"; then
                print_error "session record $file has compose='$value'; expected one of ${CCY_REGISTRY_COMPOSE_OUTCOMES[*]}."
                return 1
            fi
            REC_COMPOSE="$value"
            ;;
        fresh-if-no-conversation) REC_FRESH="${value:-<empty>}" ;;
        arg) REC_ARGS+=("$value") ;;
        *)
            print_error "session record $file has an unknown key '$key' and is not read."
            return 1
            ;;
        esac
    done
    if [[ "$first" == true ]]; then
        print_error "session record $file is empty."
        return 1
    fi
    for key in NAME DIR LAUNCHER PREFIX RESTORE; do
        local -n field="REC_$key"
        if [[ -z "$field" ]]; then
            print_error "session record $file is missing its ${key,,} field."
            return 1
        fi
    done
    if [[ "$REC_RESTORE" != yes && "$REC_RESTORE" != no || "$REC_FRESH" != "" && "$REC_FRESH" != yes ]]; then
        print_error "session record $file has restore='$REC_RESTORE' (yes or no) or fresh-if-no-conversation='$REC_FRESH' (only yes)."
        return 1
    fi
}

# The line a failed session's window is held on, which is how verify-restore tells a pane
# whose launcher has already exited from one that is still starting. It is spliced into a
# single-quoted printf format in the trampoline, so it must hold no quote and no percent.
CCY_SESSION_ENDED_TEXT="Press Enter to close this session."

# ccy_registry_trampoline <record-path> <session-name> <prefix> — the `bash -c` string a
# session's tmux pane runs, printed. It runs the launcher (the pane's remaining arguments), removes the
# record the moment the launcher RETURNS — a returned launcher is an ended session, whatever
# its status — and on a non-zero status holds the window so the error can be read. A record a
# close marked kept (registry.MarkKept) stays.
#
# The removal is here and nowhere else, because this is the one place that runs after the
# session's command and does not run when the session is killed. That asymmetry is the
# whole feature: a reboot kills the pane's bash before it gets here, and the record stays.
# The dollars are literal: they expand in the bash tmux starts, not in the caller.
#
# The one returned launcher that is not an ended session is status 88,
# CCY_EXIT_UNATTENDED_STOP (lib/unattended-stop.bash): a launch nobody attended stopped where
# only a person could go on, so its record is kept for the next restore and the held line says
# so. The launcher writes why to CCY_UNATTENDED_STOP_FILE, <registry>/../stopped/<session name>
# (the session's name, never the record file's, which a record edited by hand need not share:
# fedora-desktop#401), which this clears first, so it only ever says why the latest start
# stopped; verify-restore reports NOT-STARTED <reason> from it (fedora-desktop#283).
# This string starts a new session, with a person there to read a failure. Its Go twin,
# registry.Trampoline, starts one again from its record and keeps it on every failure.
ccy_registry_trampoline() {
    local record="${1:?ccy_registry_trampoline requires a record path}" name="${2:?ccy_registry_trampoline requires a session name}"
    local prefix="${3:?ccy_registry_trampoline requires a prefix}" quoted
    printf -v quoted '%q\n%q\n%q' "$record" "${record%/*}/../stopped/${name}" "${record%/*}/../kept/${name}"
    local stop="${quoted#*$'\n'}" mark="${quoted##*$'\n'}"
    stop="${stop%$'\n'*}"
    # The pane option says to restore, list and forget that the launcher has returned and the
    # pane is only held (screen.EndedOption). Only a trampoline that is the pane's own process
    # sets it.
    local ended="[ -z \"\${TMUX_PANE-}\" ] || [ \"\$(tmux display-message -p -t \"\$TMUX_PANE\" '#{pane_pid}')\" != \"\$\$\" ] || tmux set-option -p -t \"\$TMUX_PANE\" @ccy-ended 1"
    printf '%s' "rm -f -- ${stop} ${mark}; CCY_UNATTENDED_STOP_FILE=${stop} \"\$@\"; rc=\$?; if [ \"\$rc\" -eq 88 ]; then ${ended}; printf '\\n${prefix}: nobody was there to answer, so its record is kept for the next restore.\\n${prefix} did not start: unattended. ${CCY_SESSION_ENDED_TEXT}\\n'; read -r; exit \"\$rc\"; fi; [ -e ${mark} ] || rm -f -- ${quoted%%$'\n'*}; if [ \"\$rc\" -ne 0 ]; then ${ended}; printf '\\n${prefix} exited with status %s. ${CCY_SESSION_ENDED_TEXT}\\n' \"\$rc\"; read -r; fi; exit \"\$rc\""
}

# ccy_restore_passphrase_check <file> — is this a usable SSH key passphrase file for a
# restore? On a headless server play-claude-yolo.yml writes the vault's github_ssh_passphrase
# to it, and names it to ccy-sessions-restore.service through a drop-in, so a restored ccy
# session can unlock its key with nobody at the keyboard. A regular file, owned by this user,
# readable by nobody else, not empty. Says why not on stderr and returns 1; a session that
# went ahead without it would stop at ssh-add's passphrase prompt with nobody to answer.
ccy_restore_passphrase_check() {
    local file="$1" owner mode
    local fix="Re-run play-claude-yolo.yml on this server (it writes the file from github_ssh_passphrase in host_vars)."
    if [[ ! -f "$file" ]]; then
        print_error "the SSH key passphrase file for session restore is missing: $file. $fix"
        return 1
    fi
    if ! owner=$(stat -c %u -- "$file") || ! mode=$(stat -c %a -- "$file"); then
        print_error "could not read the owner and mode of the session-restore passphrase file $file."
        return 1
    fi
    if [[ "$owner" != "$(id -u)" ]]; then
        print_error "the session-restore passphrase file $file is owned by uid $owner, not by you. $fix"
        return 1
    fi
    if [[ "$mode" != 600 && "$mode" != 400 ]]; then
        print_error "the session-restore passphrase file $file has mode $mode; it must be readable by you alone (600). $fix"
        return 1
    fi
    if [[ ! -r "$file" || ! -s "$file" ]]; then
        print_error "the session-restore passphrase file $file is unreadable or empty. $fix"
        return 1
    fi
}

# ccy_restore_passphrase_take <session-restore true|false> — the launcher's half. Moves
# CCY_RESTORE_SSH_PASSPHRASE_FILE out of the environment into RESTORE_SSH_PASSPHRASE_FILE, so
# nothing this launch starts inherits it. Only ccy-sessions restore sets it, and only beside
# CCY_SESSION_RESTORE=1: on any other launch it is refused, so an ordinary launch can never
# unlock a key through askpass. On a restore the file is checked before anything else runs.
RESTORE_SSH_PASSPHRASE_FILE=""
ccy_restore_passphrase_take() {
    local session_restore="$1"
    RESTORE_SSH_PASSPHRASE_FILE="${CCY_RESTORE_SSH_PASSPHRASE_FILE:-}"
    unset CCY_RESTORE_SSH_PASSPHRASE_FILE
    [[ -n "$RESTORE_SSH_PASSPHRASE_FILE" ]] || return 0
    if [[ "$session_restore" != true ]]; then
        print_error "CCY_RESTORE_SSH_PASSPHRASE_FILE is set on a launch that is not a session restore; only ccy-sessions restore sets it."
        RESTORE_SSH_PASSPHRASE_FILE=""
        return 1
    fi
    ccy_restore_passphrase_check "$RESTORE_SSH_PASSPHRASE_FILE"
}
