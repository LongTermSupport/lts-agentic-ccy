// Package claudeversion says which Claude Code version an image build installs.
package claudeversion

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// Latest asks for the newest release the registry has.
const Latest = "latest"

var exactVersion = regexp.MustCompile(`^[0-9]+\.[0-9]+\.[0-9]+(-[0-9A-Za-z.]+)?$`)

// Wanted is what the host's version file asks for: an exact version, or Latest. No file asks for
// Latest. The file holds one such line; blank lines and # comments are ignored.
func Wanted(path string) (string, error) {
	raw, err := os.ReadFile(filepath.Clean(path))
	if errors.Is(err, os.ErrNotExist) {
		return Latest, nil
	}
	if err != nil {
		return "", fmt.Errorf("the Claude Code version file cannot be read: %w", err)
	}
	var words []string
	for line := range strings.Lines(string(raw)) {
		if line = strings.TrimSpace(line); line != "" && !strings.HasPrefix(line, "#") {
			words = append(words, line)
		}
	}
	if len(words) != 1 || (words[0] != Latest && !exactVersion.MatchString(words[0])) {
		return "", fmt.Errorf("the Claude Code version file %s must hold one line, %q or an exact version such as 2.1.300; it holds %q",
			path, Latest, words)
	}
	return words[0], nil
}

// Exact turns wanted into an exact version, asking latest for the registry's document only when
// wanted is Latest.
func Exact(wanted string, latest func() ([]byte, error)) (string, error) {
	if wanted != Latest {
		return wanted, nil
	}
	body, err := latest()
	if err != nil {
		return "", fmt.Errorf("the registry could not be asked for the latest Claude Code: %w", err)
	}
	var doc struct {
		Version string `json:"version"`
	}
	if err := json.Unmarshal(body, &doc); err != nil {
		return "", fmt.Errorf("the registry's answer for the latest Claude Code is not JSON: %w", err)
	}
	if !exactVersion.MatchString(doc.Version) {
		return "", fmt.Errorf("the registry's answer for the latest Claude Code names no exact version: %q", doc.Version)
	}
	return doc.Version, nil
}
