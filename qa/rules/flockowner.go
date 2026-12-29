package rules

import (
	"go/types"

	"golang.org/x/tools/go/analysis"
)

const flockOwner = "internal/flock"

// FlockOwner keeps every flock behind the package that unlocks before it closes.
var FlockOwner = &analysis.Analyzer{
	Name: "project_flock_owner",
	Doc: `project_flock_owner flags any use of syscall.Flock or unix.Flock outside internal/flock.

A flock belongs to the open file description, and a process being started holds a copy of every
descriptor until it execs, so a lock let go by closing alone can still be held.

Not caught: closing a locked file without its Lock's Release, and a lock taken by a program. A play
lock delegated to a child is closed, not unlocked, by design: the child holds it too and may still
be running its play, which an unlock would leave unprotected (playlock's Delegate).

How to fix: flock.Take, then Release; flock.Busy to ask whether another holds it.`,
	Run:        perPass(runFlockOwner),
	ResultType: noResultType,
}

func runFlockOwner(pass *analysis.Pass) {
	if ownedBy(pass.Pkg.Path(), flockOwner) {
		return
	}
	for ident, obj := range pass.TypesInfo.Uses {
		if isDirectFlock(obj) {
			pass.Reportf(ident.Pos(), "take and let go of a lock with internal/flock: closing alone can leave it held")
		}
	}
}

func isDirectFlock(obj types.Object) bool {
	fn, ok := obj.(*types.Func)
	if !ok || fn.Name() != "Flock" || fn.Pkg() == nil || !isPlainFunc(fn) {
		return false
	}
	path := fn.Pkg().Path()
	return path == "syscall" || path == "golang.org/x/sys/unix"
}
