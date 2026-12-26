#!/bin/bash
# The status of a reader in a process substitution, carried in its own output.
#
# bash keeps that status only until another child takes its place, so `wait "$!"` afterwards can
# fail although the reader succeeded (issues 24, 25). A reader whose output is NUL separated, and
# so cannot be captured in a variable, ends its stream with its status instead:
#
#   mapfile -d '' -t list < <(ccy_status_begin; reader ...)
#   ccy_take_status list rc

# ccy_status_begin — inside the substitution, before the reader: its exit writes the status. A
# signal is turned into an exit, since bash's EXIT trap on its own reads a killed reader as 0.

# Picked at load time, so no argument a reader prints can be written to look like its status.
CCY_STATUS_MARK="ccy-status-${RANDOM}${RANDOM}${RANDOM}:"

ccy_status_begin() {
    # The leading NUL ends a last record the reader left open.
    trap 'printf "\0%s%s\0" "$CCY_STATUS_MARK" "$?"' EXIT
    trap 'exit 129' HUP
    trap 'exit 130' INT
    trap 'exit 143' TERM
}

# ccy_take_status <array-name> <status-name> — take the status off the end of the array. A stream
# with no status record is a reader that did not finish: status 1, said on stderr.
ccy_take_status() {
    local -n ccy_status_list="${1:?ccy_take_status requires an array name}"
    local ccy_status_name="${2:?ccy_take_status requires a status name}"
    local ccy_status_last=""
    if [ "${#ccy_status_list[@]}" -gt 0 ]; then
        ccy_status_last="${ccy_status_list[-1]}"
    fi
    if [[ ! "$ccy_status_last" =~ ^"$CCY_STATUS_MARK"[0-9]+$ ]]; then
        printf 'ccy_take_status: the reader of %s ended without a status.\n' "$1" >&2
        printf -v "$ccy_status_name" '%s' 1
        return 0
    fi
    unset 'ccy_status_list[-1]'
    # The leading NUL of the status, when the reader had closed its own last record.
    if [ "${#ccy_status_list[@]}" -gt 0 ] && [ -z "${ccy_status_list[-1]}" ]; then
        unset 'ccy_status_list[-1]'
    fi
    printf -v "$ccy_status_name" '%s' "${ccy_status_last#"$CCY_STATUS_MARK"}"
}
