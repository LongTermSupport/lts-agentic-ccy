// Package unitnames holds the names ccy gives the user units that finish a machine restart, and
// the drop-in and variable that carry the restore's passphrase file. It imports nothing, so every
// package that names one of these takes it from here and none writes the text itself.
package unitnames

const (
	// RestoreService starts the sessions recorded at the last shutdown.
	RestoreService = "ccy-sessions-restore.service"
	// SetGoingService types into each restored session's prompt once it has drawn.
	SetGoingService = "ccy-sessions-set-going.service"
	// PostBootService finishes a restart that `ccy-sessions restart-vm` began.
	PostBootService = "ccy-sessions-post-boot.service"
	// UnlockDropIn is the restore's drop-in, under the owner's home, that carries the passphrase file.
	UnlockDropIn = ".config/systemd/user/" + RestoreService + ".d/ssh-unlock.conf"
	// UnlockFileEnv is the variable the drop-in sets to that file's path.
	UnlockFileEnv = "CCY_RESTORE_SSH_PASSPHRASE_FILE"
)
