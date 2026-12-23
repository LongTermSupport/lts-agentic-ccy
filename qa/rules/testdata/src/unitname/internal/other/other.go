package other

const setGoing = "ccy-sessions-set-going.service" // want `project_unit_name_literal`

const restoreWants = "/home/o/.config/systemd/user/default.target.wants/ccy-sessions-restore.service" // want `project_unit_name_literal`

const dropIn = ".config/systemd/user/ccy-sessions-restore.service.d/ssh-unlock.conf" // want `project_unit_name_literal`

const passphraseEnv = "CCY_RESTORE_SSH_PASSPHRASE_FILE" // want `project_unit_name_literal`

const postBoot = "ccy-sessions-" + "post-boot.service" // want `project_unit_name_literal`

// Prose that mentions a unit is not the unit's name: the whole text is judged.
const prose = "ccy-sessions-restore.service is not enabled, so no boot starts the sessions"

// A unit that is not one of the three is another rule's business.
const failover = "ccy-token-failover.service"

const unrelated = "set-going"
