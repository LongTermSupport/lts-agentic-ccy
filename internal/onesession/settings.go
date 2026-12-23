package onesession

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

var errNotAnObject = errors.New("onesession: the settings are not a JSON object")

// Settings is settings (a JSON object, or nothing) with Env in its env block. Claude Code writes
// a settings file's env block over what it inherited; passed as the launch's --settings, this
// one outranks a user's and a project's.
func Settings(settings []byte) ([]byte, error) {
	object := map[string]json.RawMessage{}
	if len(settings) > 0 {
		if err := json.Unmarshal(settings, &object); err != nil {
			return nil, fmt.Errorf("%w: %w", errNotAnObject, err)
		}
		if object == nil {
			return nil, errNotAnObject
		}
	}
	env := map[string]string{}
	if block, ok := object["env"]; ok {
		if err := json.Unmarshal(block, &env); err != nil {
			return nil, fmt.Errorf("onesession: the settings' env block: %w", err)
		}
		if env == nil {
			env = map[string]string{}
		}
	}
	for _, pair := range Env() {
		name, value, found := strings.Cut(pair, "=")
		if !found {
			return nil, fmt.Errorf("onesession: %q is not NAME=VALUE", pair)
		}
		env[name] = value
	}
	block, err := json.Marshal(env)
	if err != nil {
		return nil, fmt.Errorf("onesession: the env block: %w", err)
	}
	object["env"] = block
	out, err := json.Marshal(object)
	if err != nil {
		return nil, fmt.Errorf("onesession: the settings: %w", err)
	}
	return out, nil
}
