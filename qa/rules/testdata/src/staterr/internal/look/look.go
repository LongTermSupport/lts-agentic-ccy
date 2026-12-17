// Package look reads whether a path is there, rightly and wrongly.
package look

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
)

// readAsNotThere is the defect: any error means the file is not there.
func readAsNotThere(p string) bool {
	if _, err := os.Lstat(p); err != nil { // want `error is read only as nil`
		return false
	}
	return true
}

func existsByNil(p string) bool {
	_, err := os.Stat(p) // want `error is read only as nil`
	return err == nil
}

func presentByNil(p string) string {
	if _, err := os.Stat(p); err == nil { // want `error is read only as nil`
		return "present"
	}
	return "absent"
}

func throughARoot(r *os.Root, rel string) bool {
	if _, err := r.Lstat(rel); err != nil { // want `error is read only as nil`
		return false
	}
	return true
}

func throughFS(fsys fs.FS, name string) bool {
	_, err := fs.Stat(fsys, name) // want `error is read only as nil`
	return err == nil
}

func reassignedThenRead(p string) error {
	_, err := os.Stat(p) // want `error is read only as nil`
	if err != nil {
		p = "other"
	}
	err = os.Remove(p)
	return err
}

// returned is the error handed back with the path.
func returned(p string) (bool, error) {
	_, err := os.Lstat(p)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("look at %s: %w", p, err)
	}
	return true, nil
}

func notExistTested(p string) bool {
	_, err := os.Stat(p)
	if os.IsNotExist(err) {
		return false
	}
	return err == nil
}

func handedOn(p string, report func(error)) {
	_, err := os.Stat(p)
	if err != nil {
		report(err)
	}
}

func returnedDirect(p string) (os.FileInfo, error) {
	return os.Stat(p)
}

func namedResult(p string) (found bool, err error) {
	_, err = os.Stat(p)
	return
}

func storedInAField(p string, out *struct{ err error }) {
	_, err := os.Stat(p)
	out.err = err
}

// branchAssigned stats in each branch and returns the error after: neither is the defect.
func branchAssigned(first bool, a, b string) error {
	var err error
	if first {
		_, err = os.Stat(a)
	} else {
		_, err = os.Stat(b)
	}
	if err != nil {
		return err
	}
	return nil
}

// closureAssignsOuter hands the error out through a variable of the function around the closure.
func closureAssignsOuter(p string) error {
	var err error
	look := func() { _, err = os.Stat(p) }
	look()
	return err
}

// closureOwnError reads its own error only as nil: the defect, inside a closure.
func closureOwnError(p string) bool {
	look := func() bool {
		_, err := os.Stat(p) // want `error is read only as nil`
		return err == nil
	}
	return look()
}

// absentTested tests absence by the kit's helper, which counts a plain file above as absent.
func absentTested(p string, absent func(error) bool) (bool, error) {
	_, err := os.Stat(p)
	if absent(err) {
		return false, nil
	}
	return err == nil, err
}

func throughARootRight(r *os.Root, rel string) (bool, error) {
	_, err := r.Lstat(rel)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	return err == nil, err
}
