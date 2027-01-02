package ccystart

import (
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"path"
	"path/filepath"
	"slices"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/rootfs"
)

// Claude Code runs a language server only for a plugin it has loaded, so each server the image
// has needs one. PHPantom's is a file of the image; the others are written at the start, from
// here, so that a server installed in a custom image or left out of it needs no file of its own.
//
//go:embed lsp
var lspPlugins embed.FS

const (
	lspRoot        = "lsp"
	phpPlugin      = "phpantom-lsp"
	pluginManifest = ".claude-plugin/plugin.json"
	pluginDirFlag  = "--plugin-dir"
)

// languageServers hands claude a plugin for every language server on the PATH, for this session
// only: nothing is installed, asked or fetched.
func (s *start) languageServers() error {
	if s.arg0() != claudeCmd {
		return nil
	}

	dirs, err := s.languageServerPlugins()
	if err != nil {
		s.sayf("✗ CCY: could not set up the language server plugins: %v\n", err)

		return errRefused
	}

	flags := make([]string, 0, 2*len(dirs))
	for _, dir := range dirs {
		flags = append(flags, pluginDirFlag, dir)
	}

	s.cmd.Args = slices.Concat(s.cmd.Args[:1], flags, s.cmd.Args[1:])

	return nil
}

// languageServerPlugins are the directories of the plugins whose servers are all here, in the
// order of their names.
func (s *start) languageServerPlugins() ([]string, error) {
	embedded, err := lspPlugins.ReadDir(lspRoot)
	if err != nil {
		return nil, err
	}

	names := []string{phpPlugin}
	for _, entry := range embedded {
		names = append(names, entry.Name())
	}

	slices.Sort(names)

	var dirs []string

	for _, name := range names {
		dir, err := s.languageServerPlugin(name)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", name, err)
		}

		if dir != "" {
			dirs = append(dirs, dir)
		}
	}

	return dirs, nil
}

// languageServerPlugin is the directory of the plugin name, "" when this image has no use for it.
func (s *start) languageServerPlugin(name string) (string, error) {
	dir := filepath.Join(s.Paths.ImageRoot, "plugins", name)

	var (
		manifest []byte
		err      error
	)

	if name == phpPlugin {
		manifest, err = rootfs.ReadFile(filepath.Join(dir, pluginManifest))
	} else {
		dir = filepath.Join(s.Paths.LSPDir, name)
		manifest, err = lspPlugins.ReadFile(path.Join(lspRoot, name, "plugin.json"))
	}

	if err != nil {
		return "", err
	}

	found, err := s.serversFound(manifest)
	if err != nil || !found {
		return "", err
	}

	if name != phpPlugin {
		if err := writeWhole(filepath.Join(dir, pluginManifest), manifest); err != nil {
			return "", err
		}
	}

	return dir, nil
}

// serversFound is whether the manifest names a language server and each one it names is on the
// PATH.
func (s *start) serversFound(manifest []byte) (bool, error) {
	var plugin struct {
		LSPServers map[string]struct {
			Command string `json:"command"`
		} `json:"lspServers"`
	}

	if err := json.Unmarshal(manifest, &plugin); err != nil {
		return false, fmt.Errorf("its manifest is not JSON: %w", err)
	}

	for _, server := range plugin.LSPServers {
		_, err := s.LookPath(server.Command)
		if errors.Is(err, exec.ErrNotFound) {
			return false, nil
		}

		if err != nil {
			return false, err
		}
	}

	return len(plugin.LSPServers) > 0, nil
}
