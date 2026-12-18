package tokenfailover

import (
	"reflect"
	"testing"
)

func TestDeclaredReadsEachSessionsPermittedTokensInOrderAsTiers(t *testing.T) {
	got, err := Declared([]byte("# a comment\nccy-a work spare\n\nccy-b spare,reserve work\n"))
	if err != nil {
		t.Fatal(err)
	}
	want := map[string][][]string{"ccy-a": {{"work"}, {"spare"}}, "ccy-b": {{"spare", "reserve"}, {"work"}}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

// lts-agentic-ccy#222: a host cc seat is a session too, and one line naming it must not make the
// whole lists file unreadable.
func TestDeclaredReadsAHostCcSeatsLineBesideACcySessions(t *testing.T) {
	got, err := Declared([]byte("ccy-a work spare\ncc-b spare\n"))
	if err != nil {
		t.Fatal(err)
	}

	want := map[string][][]string{"ccy-a": {{"work"}, {"spare"}}, "cc-b": {{"spare"}}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestATierListsItsTokensFlatInTheOrderOfTheLine(t *testing.T) {
	got := Tokens([][]string{{"spare", "reserve"}, {"work"}})
	if !reflect.DeepEqual(got, []string{"spare", "reserve", "work"}) {
		t.Fatalf("got %v", got)
	}
}

func TestDeclaredRefusesATierWithAnEmptyMember(t *testing.T) {
	for _, line := range []string{"ccy-a work,\n", "ccy-a ,work\n", "ccy-a work,,spare\n"} {
		if _, err := Declared([]byte(line)); err == nil {
			t.Errorf("%q is accepted", line)
		}
	}
}

func TestDeclaredRefusesALineThatIsNoSessionAndTokens(t *testing.T) {
	for _, line := range []string{"not-a-session work\n", "ccz-a work\n", "cc- work\n", "ccyx work\n"} {
		if _, err := Declared([]byte(line)); err == nil {
			t.Errorf("%q names no ccy or cc session and is accepted", line)
		}
	}
}

func TestDefaultMaxUsageIsTheFailoversOwnLimit(t *testing.T) {
	if DefaultMaxUsage != 70.0 {
		t.Fatalf("the report flags what the failover would move: %v", DefaultMaxUsage)
	}
}
