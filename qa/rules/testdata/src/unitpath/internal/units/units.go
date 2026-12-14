// Package units holds unit texts in the shapes the rule judges: a unit that runs a command from the
// user's ~/.local/bin with and without that directory on its PATH.
package units

const home = "%h"

const binary = ".local/bin/ccy-teams"

// The defect: the unit's command is named by its path, so it starts, but nothing it runs by bare
// name finds the user's commands under the PATH systemd gives a unit started at boot.
const sweepOff = "[Unit]\nDescription=sweep\n[Service]\nType=oneshot\nExecStart=%h/.local/bin/ccy-teams seats sweep\n" // want `runs a command from the user's ~/.local/bin`

// The same unit once the directory is on its PATH.
const sweepOn = "[Unit]\nDescription=sweep\n[Service]\nEnvironment=PATH=%h/.local/bin:/usr/local/bin:/usr/bin\nExecStart=%h/.local/bin/ccy-teams seats sweep\n"

// The command's path built from constants is still judged, on the text the constants make.
const built = "[Service]\nExecStart=" + home + "/" + binary + "\n" // want `runs a command from the user's ~/.local/bin`

const builtOn = "[Service]\nEnvironment=PATH=" + home + "/.local/bin:/usr/bin\nExecStart=" + home + "/" + binary + "\n"

// A literal in a call is judged as well as one held in a constant.
func write(string) {}

func inline() {
	write("[Service]\nExecStartPost=$HOME/.local/bin/tool\n") // want `runs a command from the user's ~/.local/bin`
	write("[Service]\nEnvironment=PATH=$HOME/.local/bin:/usr/bin\nExecStartPost=$HOME/.local/bin/tool\n")
}

// A tilde or a /home/<user> path names the same directory.
const tilde = "[Service]\nExecStartPre=~/.local/bin/prepare\nExecStart=/usr/bin/true\n"                       // want `runs a command from the user's ~/.local/bin`
const homePath = "[Service]\nExecStart=/home/someone/.local/bin/tool\n"                                      // want `runs a command from the user's ~/.local/bin`
const homePathOn = "[Service]\nEnvironment=PATH=/home/someone/.local/bin:/usr/bin\nExecStart=/home/someone/.local/bin/tool\n"

// The directory later in the PATH, with a trailing slash, in a quoted Environment= beside another
// assignment: all put it on the PATH.
const later = "[Service]\nEnvironment=\"LANG=C\" \"PATH=/usr/local/bin:%h/.local/bin/:/usr/bin\"\nExecStart=%h/.local/bin/tool\n"

// A PATH that names another directory under .local, a PATH of another variable's name and an
// Environment= that sets no PATH do not put the directory on the PATH.
const wrongDir = "[Service]\nEnvironment=PATH=%h/.local/bin-old:/usr/bin\nExecStart=%h/.local/bin/tool\n" // want `runs a command from the user's ~/.local/bin`
const notPath = "[Service]\nEnvironment=MYPATH=%h/.local/bin\nExecStart=%h/.local/bin/tool\n"             // want `runs a command from the user's ~/.local/bin`
const noPath = "[Service]\nEnvironment=LANG=C\nExecStart=%h/.local/bin/tool\n"                          // want `runs a command from the user's ~/.local/bin`

// A unit that runs only system commands, a text with no service section and a text that names the
// directory in a key that runs nothing are not judged.
const system = "[Service]\nExecStart=/usr/bin/podman system prune\n"
const timer = "[Timer]\nOnActiveSec=30s\n"
const description = "[Service]\nDescription=see %h/.local/bin/tool\nExecStart=/usr/bin/true\n"
const unrelated = "ExecStart=%h/.local/bin/tool is how the unit starts"
