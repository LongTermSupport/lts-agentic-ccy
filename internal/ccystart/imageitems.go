package ccystart

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"slices"
	"strings"
)

const (
	// itemsRecord names, one a line, what the last start installed in the state directory.
	itemsRecord  = "image-items"
	skillsDir    = "skills"
	pluginItem   = "plugins/phpantom-lsp/.claude-plugin"
	childItem    = "skills/child-claude"
	envChildMode = "CCY_CHILD_CLAUDE"
)

// imageItem is a directory the image installs into the state directory.
type imageItem struct{ name, source string }

// imageItems makes what the image installs in the state directory match this image: an item an
// earlier start recorded and this image does not install is removed. An item no record names is
// the user's.
func (s *start) imageItems() error {
	if err := s.syncItems(); err != nil {
		s.sayf("✗ CCY: could not bring %s up to the image: %v\n", s.Paths.StateDir, err)

		return errRefused
	}

	return nil
}

func (s *start) syncItems() (err error) {
	image, err := os.OpenRoot(s.Paths.ImageRoot)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, image.Close()) }()

	state, err := os.OpenRoot(s.Paths.StateDir)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, state.Close()) }()

	items, err := s.shipped(image.FS())
	if err != nil {
		return err
	}

	recorded, err := readRecord(state)
	if err != nil {
		return err
	}

	var record strings.Builder

	for _, item := range items {
		record.WriteString(item.name + "\n")
	}

	for _, name := range recorded {
		if slices.ContainsFunc(items, func(i imageItem) bool { return i.name == name }) {
			continue
		}

		if err := state.RemoveAll(name); err != nil {
			return err
		}

		s.sayf("CCY: removed %s, which this image no longer installs\n", name)
	}

	if !slices.ContainsFunc(items, func(i imageItem) bool { return i.name == childItem }) {
		if err := s.unrecordedChildSkill(state); err != nil {
			return err
		}
	}

	for _, item := range items {
		if err := mirror(image.FS(), item.source, state, item.name); err != nil {
			return fmt.Errorf("%s: %w", item.name, err)
		}
	}

	return state.WriteFile(itemsRecord, []byte(record.String()), 0o600)
}

func (s *start) shipped(image fs.FS) ([]imageItem, error) {
	entries, err := fs.ReadDir(image, skillsDir)
	if err != nil {
		return nil, fmt.Errorf("the image's skills: %w", err)
	}

	items := []imageItem{{pluginItem, pluginItem}}

	for _, entry := range entries {
		name := path.Join(skillsDir, entry.Name())
		items = append(items, imageItem{name, name})
	}

	if s.get(envChildMode) == "1" {
		items = append(items, imageItem{childItem, "optional/child-claude/" + childItem})
	}

	return items, nil
}

// readRecord is the last start's record. A line that is not an item a start could have written
// refuses the whole record, as the directory it sits in is the project's to write.
func readRecord(state *os.Root) ([]string, error) {
	data, err := state.ReadFile(itemsRecord)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}

	if err != nil {
		return nil, err
	}

	names := strings.Fields(string(data))
	for _, name := range names {
		skill, isSkill := strings.CutPrefix(name, skillsDir+"/")
		if name == pluginItem || isSkill && skill != "." && skill != ".." && !strings.Contains(skill, "/") {
			continue
		}

		return nil, fmt.Errorf("%s names %q, which no start installs: remove the file", itemsRecord, name)
	}

	return names, nil
}

// unrecordedChildSkill removes a child-claude skill that no record names, as long as it is the
// shipped one.
func (s *start) unrecordedChildSkill(state *os.Root) error {
	if _, err := state.Lstat(childItem); errors.Is(err, fs.ErrNotExist) {
		return nil
	} else if err != nil {
		return err
	}

	text, err := state.ReadFile(childItem + "/SKILL.md")
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}

	if !bytes.Contains(text, []byte("\nname: child-claude\n")) {
		s.sayf("WARNING: %s is not the shipped skill: left untouched\n", childItem)

		return nil
	}

	s.sayf("CCY: child-claude mode is off: removed the skill an earlier session installed\n")

	return state.RemoveAll(childItem)
}

// mirror makes the directory name in state hold exactly what source holds in the image.
func mirror(image fs.FS, source string, state *os.Root, name string) error {
	if err := state.RemoveAll(name); err != nil {
		return err
	}

	from, err := fs.Sub(image, source)
	if err != nil {
		return err
	}

	return fs.WalkDir(from, ".", func(rel string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}

		target := path.Join(name, rel)
		if entry.IsDir() {
			return state.MkdirAll(target, 0o755)
		}

		info, err := entry.Info()
		if err != nil {
			return err
		}

		if !info.Mode().IsRegular() {
			return fmt.Errorf("%s is not a regular file", rel)
		}

		data, err := fs.ReadFile(from, rel)
		if err != nil {
			return err
		}

		return state.WriteFile(target, data, 0o644|info.Mode().Perm()&0o111)
	})
}
