package screenwatch

import "github.com/LongTermSupport/lts-agentic-ccy/internal/userunit"

// ServiceName is the owner's user unit that runs the detector. ccy owns its text, so no other
// repository writes a copy of it.
const ServiceName = "ccy-session-screen-watch.service"

// userUnitDir is where the unit goes, under the owner's home.
const userUnitDir = ".config/systemd/user/"

// service is the detector as a long-running unit: it keeps its hold counters between samples and
// is sampling every 20 s, which a timer's one run a minute cannot do. A crash is restarted after
// 30 s; the state file keeps open episodes across it.
const service = `[Unit]
Description=Tell a team's coordinator of a ccy session left on a screen that is not a normal one

[Service]
ExecStart=%h/.local/bin/ccy-session-screen-watch
Restart=always
RestartSec=30
NoNewPrivileges=yes

[Install]
WantedBy=default.target
`

// Units is the one unit.
func Units() []userunit.Unit {
	return []userunit.Unit{{Name: ServiceName, Path: userUnitDir + ServiceName, Text: service}}
}
