package unitnames

// The defining package is the one place the names are written out.
const (
	RestoreService  = "ccy-sessions-restore.service"
	SetGoingService = "ccy-sessions-set-going.service"
	PostBootService = "ccy-sessions-post-boot.service"
	UnlockDropIn    = ".config/systemd/user/" + RestoreService + ".d/ssh-unlock.conf"
	UnlockFileEnv   = "CCY_RESTORE_SSH_PASSPHRASE_FILE"
)
