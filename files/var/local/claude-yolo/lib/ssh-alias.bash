#!/bin/bash
# The launch's extra GitHub aliases (--ssh-alias, issue 207): the Go command _ccy-ssh-alias
# (internal/sshalias) resolves each alias through ssh -G and renders its stanza and pins; each
# alias's key rides the launch's one key loop (build_ssh_mounts_and_validate), mounted read-only
# and probed like any --ssh-key. Requires print_error (common-pure.bash).

# ccy_ssh_alias_key <key> — whether the key is an alias's. Such a key is mounted like any key but
# is not an identity of the container's agent (SSH_KEY_PATHS): the entrypoint loads those into the
# agent, or lists them under Host github.com, and a deploy key there is offered to every connection.
ccy_ssh_alias_key() {
    local alias_key
    for alias_key in "${CCY_SSH_ALIAS_KEYS[@]:-}"; do
        [ "$alias_key" = "$1" ] && return 0
    done
    return 1
}

# ccy_ssh_alias <args...> — the command, or 1 naming it when it is not installed: an alias must
# never be dropped silently, so a launch that asks for one without the command stops.
ccy_ssh_alias() {
    command -v _ccy-ssh-alias >/dev/null || {
        print_error "_ccy-ssh-alias is not installed, so ccy cannot use --ssh-alias: install the ccy host commands (play-claude-yolo.yml)"
        return 1
    }
    _ccy-ssh-alias "$@"
}

# ccy_ssh_alias_extend — after the project alias's own stanza is composed, append one stanza per
# alias in CCY_SSH_ALIASES (space separated) and the pins each needs. A launch with no alias
# does not reach the command. Requires SSH_KEYS, SSH_CONFIG_EXTRA_B64, SSH_KNOWN_HOSTS_PINS,
# GITHUB_ALIAS_HOST (empty when the remote is not an alias) and CCY_SELINUX_MODE.
ccy_ssh_alias_extend() {
    [ -n "${CCY_SSH_ALIASES:-}" ] || return 0
    local staged=() mounted=() key composed
    [ "${CCY_SELINUX_MODE:-off}" = off ] || staged=(--selinux)
    # A key the session's agent or the one-key agent forwards is no file in the container: it is
    # passed empty, keeping each key's position, so the command refuses an alias that names it.
    for key in "${SSH_KEYS[@]}"; do
        if [ "$key" = "$SSH_AGENT_SENTINEL" ] || ccy_agent_filter_forwards "$key"; then key=""; fi
        mounted+=("$key")
    done
    composed=$(ccy_ssh_alias compose --project "${GITHUB_ALIAS_HOST:-}" "${staged[@]}" --keys "${mounted[@]}") || return 1
    export SSH_CONFIG_EXTRA_B64=${composed%%$'\t'*}
    export SSH_KNOWN_HOSTS_PINS=${composed#*$'\t'}
}
