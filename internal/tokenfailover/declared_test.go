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
	if _, err := Declared([]byte("not-a-session work\n")); err == nil {
		t.Fatal("a line naming no ccy session is refused, as the failover refuses it")
	}
}

func TestDefaultMaxUsageIsTheFailoversOwnLimit(t *testing.T) {
	if DefaultMaxUsage != 70.0 {
		t.Fatalf("the report flags what the failover would move: %v", DefaultMaxUsage)
	}
}
