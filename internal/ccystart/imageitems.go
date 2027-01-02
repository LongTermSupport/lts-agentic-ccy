package ccystart

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/rootfs"
)

const (
	// itemsRecord lists the files a start installed in the state directory, a line each: the
	// digest of what was written, two spaces and the file's path.
	itemsRecord = "image-files"
	skillsDir   = "skills"
	// pluginsDir is Claude Code's own, and stays.
	pluginsDir = "plugins"
	// pluginItem is the image's PHPantom manifest, which the start hands to claude. No start
	// installs it: a copy in the state directory is removed, and a record may name it.
	pluginItem   = "plugins/phpantom-lsp/.claude-plugin"
	pluginText   = pluginItem + "/plugin.json"
	childItem    = "skills/child-claude"
	childText    = childItem + "/SKILL.md"
	envChildMode = "CCY_CHILD_CLAUDE"
)

type installed struct{ digest, name string }

type shippedFile struct {
	installed

	data []byte
	perm fs.FileMode
}

func digestOf(data []byte) string {
	sum := sha256.Sum256(data)

	return hex.EncodeToString(sum[:])
}

// imageItems makes the files the image installs in the state directory match this image. A file
// is removed only when the record names it and it still holds what was installed; every other
// file is the user's.
func (s *start) imageItems() error {
	if err := s.syncItems(); err != nil {
		s.sayf("✗ CCY: could not bring %s up to the image: %v\n", s.Paths.StateDir, err)

		return errRefused
	}

	return nil
}

func (s *start) syncItems() error {
	files, err := s.shipped()
	if err != nil {
		return err
	}

	old, recorded, err := s.readRecord()
	if err != nil {
		return err
	}

	current := make([]installed, 0, len(files))
	for _, file := range files {
		current = append(current, file.installed)
	}

	// Both the old files and the new are on record while they change, so that a start that fails
	// part way leaves nothing it installed unrecorded.
	if err := s.writeRecord(append(slices.Clone(old), current...)); err != nil {
		return err
	}

	if err := s.removeDropped(old, current); err != nil {
		return err
	}

	if err := s.removePluginCopy(); err != nil {
		return err
	}

	if !recorded && s.get(envChildMode) != "1" {
		if err := s.removeUnrecordedChildSkill(); err != nil {
			return err
		}
	}

	written := make([]installed, 0, len(files))

	for _, file := range files {
		ok, err := s.install(file)
		if err != nil {
			return fmt.Errorf("%s: %w", file.name, err)
		}

		if ok {
			written = append(written, file.installed)
		}
	}

	return s.writeRecord(written)
}

// shipped is every file this image installs for this session.
func (s *start) shipped() ([]shippedFile, error) {
	image := os.DirFS(s.Paths.ImageRoot)
	sources := map[string]string{skillsDir: skillsDir}

	if s.get(envChildMode) == "1" {
		sources[childItem] = "optional/child-claude/" + childItem
	}

	var files []shippedFile

	for _, target := range []string{skillsDir, childItem} {
		source, ok := sources[target]
		if !ok {
			continue
		}

		under, err := shippedUnder(image, target, source)
		if err != nil {
			return nil, fmt.Errorf("the image's %s: %w", source, err)
		}

		files = append(files, under...)
	}

	return files, nil
}

// shippedUnder is the image's files under source, each installed under target.
func shippedUnder(image fs.FS, target, source string) ([]shippedFile, error) {
	var files []shippedFile

	err := fs.WalkDir(image, source, func(at string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}

		info, err := fs.Stat(image, at)
		if err != nil {
			return err
		}

		name := target + strings.TrimPrefix(at, source)
		if !info.Mode().IsRegular() || strings.ContainsRune(name, '\n') {
			return fmt.Errorf("%q cannot be installed: not a regular file with a one-line name", at)
		}

		data, err := fs.ReadFile(image, at)
		if err != nil {
			return err
		}

		files = append(files, shippedFile{installed{digestOf(data), name}, data, 0o600 | info.Mode().Perm()&0o111})

		return nil
	})

	return files, err
}

// readRecord is the record and whether there is one. A line no start could have written refuses
// the whole record, as the directory it sits in is the project's to write.
func (s *start) readRecord() ([]installed, bool, error) {
	data, err := rootfs.ReadFile(filepath.Join(s.Paths.StateDir, itemsRecord))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, false, nil
	}

	if err != nil {
		return nil, false, err
	}

	var files []installed

	for line := range strings.Lines(string(data)) {
		digest, name, _ := strings.Cut(strings.TrimSuffix(line, "\n"), "  ")
		inItem := strings.HasPrefix(name, skillsDir+"/") || strings.HasPrefix(name, pluginItem+"/")

		if _, err := hex.DecodeString(digest); err != nil || len(digest) != 2*sha256.Size || !fs.ValidPath(name) || !inItem {
			return nil, false, fmt.Errorf("%s holds the line %q, which no start writes: remove the file", itemsRecord, line)
		}

		files = append(files, installed{digest, name})
	}

	return files, true, nil
}

func (s *start) writeRecord(files []installed) error {
	var text strings.Builder

	for _, file := range files {
		text.WriteString(file.digest + "  " + file.name + "\n")
	}

	return replaceFile(filepath.Join(s.Paths.StateDir, itemsRecord), []byte(text.String()), 0o600)
}

// ownFile reports whether name is a plain file reached from the state directory through plain
// directories only, so that nothing done to it reaches anywhere else.
func (s *start) ownFile(name string) (bool, error) {
	at := s.Paths.StateDir
	parts := strings.Split(name, "/")

	for i, part := range parts {
		at = filepath.Join(at, part)

		info, err := os.Lstat(at)
		if errors.Is(err, fs.ErrNotExist) {
			return false, nil
		}

		if err != nil {
			return false, err
		}

		last := i == len(parts)-1
		if last && info.Mode().IsRegular() {
			return true, nil
		}

		if last || !info.IsDir() {
			s.sayf("CCY: %s is not what was installed there: left untouched\n", name)

			return false, nil
		}
	}

	return false, nil
}

// removeDropped removes the recorded files this image no longer installs.
func (s *start) removeDropped(old, current []installed) error {
	for _, file := range old {
		if slices.ContainsFunc(current, func(c installed) bool { return c.name == file.name }) {
			continue
		}

		own, err := s.ownFile(file.name)
		if err != nil {
			return err
		}

		if !own {
			continue
		}

		data, err := rootfs.ReadFile(filepath.Join(s.Paths.StateDir, file.name))
		if err != nil {
			return err
		}

		// A record left by a failed start can name one file with more than one digest.
		if !slices.Contains(old, installed{digestOf(data), file.name}) {
			s.sayf("CCY: %s has changed since it was installed: left untouched\n", file.name)

			continue
		}

		if err := s.remove(file.name); err != nil {
			return err
		}

		s.sayf("CCY: removed %s, which this image no longer installs\n", file.name)
	}

	return nil
}

// remove removes the file name and then each directory of its item that it left empty.
func (s *start) remove(name string) error {
	if err := os.Remove(filepath.Join(s.Paths.StateDir, name)); err != nil {
		return err
	}

	for dir := path.Dir(name); dir != skillsDir && dir != pluginsDir; dir = path.Dir(dir) {
		at := filepath.Join(s.Paths.StateDir, dir)

		left, err := os.ReadDir(at)
		if err != nil {
			return err
		}

		if len(left) > 0 {
			break
		}

		if err := os.Remove(at); err != nil {
			return err
		}
	}

	return nil
}

// removePluginCopy removes a plugin manifest in the state directory that holds the image's own
// text, which covers a copy no record names. An image built on the base stage ships none.
func (s *start) removePluginCopy() error {
	shipped, err := rootfs.ReadFile(filepath.Join(s.Paths.ImageRoot, pluginText))
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}

	if err != nil {
		return err
	}

	own, err := s.ownFile(pluginText)
	if err != nil || !own {
		return err
	}

	text, err := rootfs.ReadFile(filepath.Join(s.Paths.StateDir, pluginText))
	if err != nil || !bytes.Equal(text, shipped) {
		return err
	}

	s.sayf("CCY: removed %s, which a session no longer needs\n", pluginText)

	return s.remove(pluginText)
}

// removeUnrecordedChildSkill removes a child-claude skill installed before there was a record, as
// long as it is the shipped one.
func (s *start) removeUnrecordedChildSkill() error {
	own, err := s.ownFile(childText)
	if err != nil || !own {
		return err
	}

	text, err := rootfs.ReadFile(filepath.Join(s.Paths.StateDir, childText))
	if err != nil {
		return err
	}

	if !bytes.Contains(text, []byte("\nname: child-claude\n")) {
		s.sayf("WARNING: %s is not the shipped skill: left untouched\n", childItem)

		return nil
	}

	s.sayf("CCY: child-claude mode is off: removed the skill an earlier session installed\n")

	return s.remove(childText)
}

// makeParents makes the directories the file name goes in, and reports false at a link. Only the
// skills directory itself may be a link: any other would take the write wherever it leads.
func (s *start) makeParents(name string) (bool, error) {
	at := s.Paths.StateDir
	parts := strings.Split(path.Dir(name), "/")

	for i, part := range parts {
		at = filepath.Join(at, part)

		info, err := os.Lstat(at)
		if errors.Is(err, fs.ErrNotExist) {
			if err := os.Mkdir(at, 0o700); err != nil {
				return false, err
			}

			continue
		}

		if err != nil {
			return false, err
		}

		linked := info.Mode()&fs.ModeSymlink != 0
		if linked && (i > 0 || part != skillsDir) {
			s.sayf("CCY: %s is reached through a link: left untouched\n", name)

			return false, nil
		}

		if !linked && !info.IsDir() {
			return false, fmt.Errorf("%s is not a directory", at)
		}
	}

	return true, nil
}

// install writes one shipped file. A link or other thing the user put in its place, or on the
// way to it, stays, and the file is then not installed.
func (s *start) install(file shippedFile) (bool, error) {
	if ok, err := s.makeParents(file.name); err != nil || !ok {
		return false, err
	}

	target := filepath.Join(s.Paths.StateDir, file.name)

	info, err := os.Lstat(target)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return false, err
	}

	if err == nil && !info.Mode().IsRegular() {
		s.sayf("CCY: %s is not a plain file: left untouched\n", file.name)

		return false, nil
	}

	return true, replaceFile(target, file.data, file.perm)
}

// replaceFile puts data at target in one step, so that no reader sees part of it.
func replaceFile(target string, data []byte, perm fs.FileMode) (err error) {
	temp, err := os.CreateTemp(filepath.Dir(target), ".ccy-*")
	if err != nil {
		return err
	}

	renamed := false

	defer func() {
		if !renamed {
			err = errors.Join(err, os.Remove(temp.Name()))
		}
	}()

	_, writeErr := temp.Write(data)
	if err := errors.Join(writeErr, temp.Chmod(perm), temp.Close()); err != nil {
		return err
	}

	if err := os.Rename(temp.Name(), target); err != nil {
		return err
	}

	renamed = true

	return nil
}
