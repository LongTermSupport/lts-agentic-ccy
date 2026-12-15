package tokenfailover

import (
	"reflect"
	"testing"
)

func TestDeclaredReadsEachSessionsPermittedTokensInOrder(t *testing.T) {
	got, err := Declared([]byte("# a comment\nccy-a work spare\n\nccy-b spare\n"))
	if err != nil {
		t.Fatal(err)
	}
	want := map[string][]string{"ccy-a": {"work", "spare"}, "ccy-b": {"spare"}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestDeclaredRefusesALineThatIsNoSessionAndTokens(t *testing.T) {
	if _, err := Declared([]byte("not-a-session work\n")); err == nil {
		t.Fatal("a line naming no ccy session is refused, as the failover refuses it")
	}
}

func TestDefaultMaxUsageIsTheFailoversOwnLimit(t *testing.T) {
	if DefaultMaxUsage != 70.0 {
		t.Fatalf("the report flags what the failover would move: %v", DefaultMaxUsage)
	}
}
