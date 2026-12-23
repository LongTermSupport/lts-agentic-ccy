package onesession

import (
	"encoding/json"
	"reflect"
	"testing"
)

func TestSettingsCarriesEnvBesideWhatWasThere(t *testing.T) {
	for name, c := range map[string]struct{ in, want string }{
		"nothing":      {"", `{"env":{"CLAUDE_CODE_DISABLE_AGENT_VIEW":"1","DISABLE_AUTOUPDATER":"1"}}`},
		"other keys":   {`{"permissions":{"deny":["x"]}}`, `{"permissions":{"deny":["x"]},"env":{"CLAUDE_CODE_DISABLE_AGENT_VIEW":"1","DISABLE_AUTOUPDATER":"1"}}`},
		"its own env":  {`{"env":{"A":"b","DISABLE_AUTOUPDATER":"0"}}`, `{"env":{"A":"b","CLAUDE_CODE_DISABLE_AGENT_VIEW":"1","DISABLE_AUTOUPDATER":"1"}}`},
		"a null block": {`{"env":null}`, `{"env":{"CLAUDE_CODE_DISABLE_AGENT_VIEW":"1","DISABLE_AUTOUPDATER":"1"}}`},
	} {
		t.Run(name, func(t *testing.T) {
			out, err := Settings([]byte(c.in))
			if err != nil {
				t.Fatal(err)
			}
			var got, want any
			if err = json.Unmarshal(out, &got); err != nil {
				t.Fatal(err)
			}
			if err = json.Unmarshal([]byte(c.want), &want); err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(got, want) {
				t.Errorf("got %s", out)
			}
		})
	}
}

func TestSettingsRefusesWhatIsNotAnObject(t *testing.T) {
	for _, in := range []string{`[]`, `null`, `{"env":[]}`, `{`} {
		if out, err := Settings([]byte(in)); err == nil {
			t.Errorf("%s passed as %s", in, out)
		}
	}
}
