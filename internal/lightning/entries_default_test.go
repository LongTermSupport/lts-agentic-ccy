package lightning

import "testing"

// An entry that names no client is the client the host_vars rule defaults to.
func TestAnEntryWithNoClientIsALightningTeam(t *testing.T) {
	got, err := parseEntries(`[{"team": "team-a", "base_url": "http://192.0.2.1:6167"}]`)
	if err != nil || len(got) != 1 || got[0].client != clientLightning {
		t.Fatalf("%+v %v", got, err)
	}
}
