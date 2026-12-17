package ccc

import (
	"slices"
	"strings"
	"testing"
)

// The host runs git in the folder after every session, so the session must not be able to rewrite
// the .git that git reads (issue 213). gitx's hardening closes what it can name; a read-only .git
// closes the rest, including a config rewritten between gitx's check and git's own read.

func folderVolumes(args []string) []string {
	var volumes []string
	for i, a := range args {
		if a == "--volume" && i+1 < len(args) {
			volumes = append(volumes, args[i+1])
		}
	}
	return volumes
}

// The read-only bind holds only while the container cannot remount it: a flag that grants
// privilege would silently undo it.
func TestTheSessionGrantsNoPrivilegeThatCouldRemountTheGit(t *testing.T) {
	args := sessionArgs(session{Agent: Claude, Folder: "/home/pat/CCC", State: "/home/pat/state", Name: "ccc-claude-1"})
	for _, a := range args {
		for _, bad := range []string{"--privileged", "--cap-add", "--security-opt", "--userns=host", "--pid=host"} {
			if strings.HasPrefix(a, bad) {
				t.Fatalf("the session argv carries %q, which could undo the read-only .git: %v", a, args)
			}
		}
	}
}

func TestTheSessionBindsTheFoldersGitReadOnlyOverItself(t *testing.T) {
	args := sessionArgs(session{Agent: Claude, Folder: "/home/pat/CCC", State: "/home/pat/state", Name: "ccc-claude-1"})
	volumes := folderVolumes(args)
	folder := slices.Index(volumes, "/home/pat/CCC:"+containerWorkspace+":z")
	git := slices.Index(volumes, "/home/pat/CCC/.git:"+containerWorkspace+"/.git:ro,z")
	if folder < 0 {
		t.Fatalf("the folder is not mounted read-write: %v", volumes)
	}
	if git < 0 {
		t.Fatalf("the folder's .git is not bound read-only over itself: %v", volumes)
	}
	// A mount over a path only takes effect when it comes after the mount that holds the path.
	if git < folder {
		t.Fatalf("the .git bind comes before the folder's own mount, which would hide it: %v", volumes)
	}
}
