package unitnames

import "testing"

// Installed hosts hold these names in their systemd state: a rename here leaves every host with
// units the new text no longer replaces, so the names are pinned to what is deployed.
func TestTheNamesAreWhatInstalledHostsHold(t *testing.T) {
	want := map[string]string{
		RestoreService:  "ccy-sessions-restore.service",
		SetGoingService: "ccy-sessions-set-going.service",
		PostBootService: "ccy-sessions-post-boot.service",
		UnlockDropIn:    ".config/systemd/user/ccy-sessions-restore.service.d/ssh-unlock.conf",
		UnlockFileEnv:   "CCY_RESTORE_SSH_PASSPHRASE_FILE",
	}

	for got, wanted := range want {
		if got != wanted {
			t.Errorf("got %q, want %q", got, wanted)
		}
	}
}
