package tokenfailover

import (
	"path/filepath"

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

// listsCondition is the failover's lists file with %S, the user manager's state directory, as its
// state home: a host that never declared a range starts no process.
const listsCondition = "%S/ccy/" + listsFile

// service is one failover run, as the owner.
const service = `[Unit]
Description=Keep declared ccy sessions on a token with usage left
ConditionPathExists=` + listsCondition + `

[Service]
Type=oneshot
Environment=PATH=%h/.local/bin:/usr/local/bin:/usr/bin
ExecStart=%h/.local/bin/_ccy-session-token-failover
NoNewPrivileges=yes
`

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

// Units is both units, the service first.
func Units() []Unit {
	return []Unit{
		{Name: ServiceName, Path: userUnitDir + ServiceName, Text: service},
		{Name: TimerName, Path: userUnitDir + TimerName, Text: timer},
	}
}
