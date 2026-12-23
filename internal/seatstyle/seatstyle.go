// Package seatstyle selects teamchat's output style for a team seat's launch.
package seatstyle

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/LongTermSupport/lts-agentic-teamchat/paths"
)

var errNotSettings = errors.New("not a JSON object of settings")

// InKit reports whether the teamchat kit holds the seat output style. Claude Code is not
// documented to say so when a selected style is missing, so a launch looks before it selects.
func InKit(kit string) (bool, error) {
	name := strings.TrimPrefix(paths.OutputStyleName, paths.PluginName+":")
	style := filepath.Join(kit, "plugin", paths.PluginName, "output-styles", name+".md")
	info, err := os.Stat(style)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("look for the seat output style: %w", err)
	}
	return info.Mode().IsRegular(), nil
}

// Select is the settings object with the seat output style selected.
func Select(settings []byte) ([]byte, error) {
	var object map[string]json.RawMessage
	if err := json.Unmarshal(settings, &object); err != nil {
		return nil, fmt.Errorf("%w: %w", errNotSettings, err)
	}
	if object == nil {
		return nil, errNotSettings
	}
	name, err := json.Marshal(paths.OutputStyleName)
	if err != nil {
		return nil, fmt.Errorf("encode the style's name: %w", err)
	}
	object["outputStyle"] = name
	out, err := json.Marshal(object)
	if err != nil {
		return nil, fmt.Errorf("encode the settings: %w", err)
	}
	return out, nil
}
