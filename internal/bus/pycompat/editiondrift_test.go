package pycompat

import (
	"reflect"
	"testing"
)

// The recorded drift is data keyed by Go's Unicode edition: a code point both editions assign
// and judge differently is an edition change, not a defect, but only a reviewed one is allowed.

func TestAnUnrecordedEditionAllowsNoDisagreement(t *testing.T) {
	found := map[rune]string{0x0295: "x", 0x1171E: "y"}
	unexplained, stale := unexplainedDisagreements("99.0.0", found, map[string]map[rune]bool{
		"17.0.0": {0x0295: true},
	})
	if want := []rune{0x0295, 0x1171E}; !reflect.DeepEqual(unexplained, want) {
		t.Errorf("unexplained = %U, want %U", unexplained, want)
	}
	if len(stale) != 0 {
		t.Errorf("stale = %U, want none for an edition with no record", stale)
	}
}

func TestARecordedDisagreementIsExplainedAndAnotherIsNot(t *testing.T) {
	found := map[rune]string{0x0295: "x", 0x1171E: "y", 0x41: "z"}
	unexplained, stale := unexplainedDisagreements("17.0.0", found, map[string]map[rune]bool{
		"17.0.0": {0x0295: true, 0x1171E: true},
	})
	if want := []rune{0x41}; !reflect.DeepEqual(unexplained, want) {
		t.Errorf("unexplained = %U, want %U", unexplained, want)
	}
	if len(stale) != 0 {
		t.Errorf("stale = %U, want none", stale)
	}
}

func TestARecordedPointThatNoLongerDisagreesIsStale(t *testing.T) {
	found := map[rune]string{0x0295: "x"}
	unexplained, stale := unexplainedDisagreements("17.0.0", found, map[string]map[rune]bool{
		"17.0.0": {0x0295: true, 0x1171E: true},
	})
	if len(unexplained) != 0 {
		t.Errorf("unexplained = %U, want none", unexplained)
	}
	if want := []rune{0x1171E}; !reflect.DeepEqual(stale, want) {
		t.Errorf("stale = %U, want %U", stale, want)
	}
}

func TestAnotherEditionsRecordNeitherExplainsNorGoesStale(t *testing.T) {
	unexplained, stale := unexplainedDisagreements("16.0.0", map[rune]string{},
		map[string]map[rune]bool{"17.0.0": {0x0295: true}})
	if len(unexplained) != 0 || len(stale) != 0 {
		t.Errorf("unexplained %U stale %U, want both empty", unexplained, stale)
	}
}

func TestTheRecordedDriftNamesOnlyEditionsGoShips(t *testing.T) {
	for edition, points := range recordedEditionDrift {
		if edition == "" || len(points) == 0 {
			t.Errorf("edition %q records %d points: an edition with no drift has no entry", edition, len(points))
		}
	}
}
