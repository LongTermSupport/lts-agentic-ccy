package tokenfailover

import (
	"fmt"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/userunit"
)

// The owner's two user units that run the failover (plan 00012). ccy owns their text, so no other
// repository writes a copy of them.
const (
	ServiceName = "ccy-token-failover.service"
	TimerName   = "ccy-token-failover.timer"
)

// userUnitDir is where the units go, under the owner's home.
const userUnitDir = ".config/systemd/user/"

// Unit is one user unit: its name, its path under the owner's home and its text.
type Unit = userunit.Unit

// ListsPath is the file a host declares its sessions' token lists in: beside the session registry
// directory, in the state directory the engine keeps its own state in.
func ListsPath(registryDir string) string {
	return filepath.Join(filepath.Dir(registryDir), listsFile)
}

// service is one failover run, as the owner. The condition names the lists file the installer
// resolved and the engine is started with the directory it sits in, so the file the unit checks
// and the file the engine reads are one fact: neither follows the user manager's own state home.
func service(lists string) string {
	return `[Unit]
Description=Keep declared ccy sessions on a token with usage left
ConditionPathExists=` + specifierSafe(lists) + `

[Service]
Type=oneshot
Environment=PATH=%h/.local/bin:/usr/local/bin:/usr/bin
Environment=` + strconv.Quote(specifierSafe(stateDirEnv+"="+filepath.Dir(lists))) + `
ExecStart=%h/.local/bin/_ccy-session-token-failover
NoNewPrivileges=yes
`
}

// stateDirEnv is the variable registry.Dir reads first.
const stateDirEnv = "CCY_STATE_DIR"

// specifierSafe is text with each % doubled, as systemd reads a literal one in a unit.
func specifierSafe(s string) string { return strings.ReplaceAll(s, "%", "%%") }

// checkLists says whether lists can be carried in a unit: an absolute path to the lists file,
// with no control character, which would end the line it is written on.
func checkLists(lists string) error {
	if !filepath.IsAbs(lists) || filepath.Base(lists) != listsFile {
		return fmt.Errorf("the lists file %q is not an absolute path to %s", lists, listsFile)
	}

	for _, r := range lists {
		if r < ' ' || r == 0x7f {
			return fmt.Errorf("the lists file %q holds a control character, which a unit cannot carry", lists)
		}
	}

	return nil
}

// timer runs the failover once a minute while the owner's user manager runs.
const timer = `[Unit]
Description=Run the ccy session token failover once a minute

[Timer]
OnActiveSec=30s
OnUnitActiveSec=60s
AccuracySec=5s

[Install]
WantedBy=timers.target
`

// Units is both units, the service first, the service naming the lists file lists.
func Units(lists string) []Unit {
	return []Unit{
		{Name: ServiceName, Path: userUnitDir + ServiceName, Text: service(lists)},
		{Name: TimerName, Path: userUnitDir + TimerName, Text: timer},
	}
}
