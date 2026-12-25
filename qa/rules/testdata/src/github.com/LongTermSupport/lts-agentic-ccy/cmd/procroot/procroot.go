package main

import (
	"fmt"
	"os"
	"strconv"
)

const root = "/proc" // want `open the process table through internal/procfs`

// Machine-wide and self entries belong to no other process.
const (
	meminfo = "/proc/meminfo"
	uidMap  = "/proc/self/uid_map"
)

// A list of directory names is not a read.
var refused = []string{"/proc", "/sys"}

func main() {
	os.DirFS("/proc")                                   // want `open the process table through internal/procfs`
	_, _ = os.ReadFile("/proc/" + strconv.Itoa(1))      // want `open the process table through internal/procfs`
	_, _ = os.ReadFile(fmt.Sprintf("/proc/%d/stat", 1)) // want `open the process table through internal/procfs`
	_, _, _, _ = root, meminfo, uidMap, refused
}
