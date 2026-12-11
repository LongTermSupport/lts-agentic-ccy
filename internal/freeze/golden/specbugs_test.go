package golden

import (
	"fmt"
	"io/fs"
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// specBug is a line of testdata/spec-bugs.md: "NN. **F. title**". The list holds the F items of the
// freeze spec's section 10 only, so a K item (reproduced on purpose) or a number the spec lacks is
// simply absent. One limit: a number moved between two F items is not caught.
var specBug = regexp.MustCompile(`^([0-9]+)\. \*\*([A-Z])\. `)

// fixedBugs reads the vendored list into number -> line.
func fixedBugs(text string) (map[int]string, error) {
	bugs := map[int]string{}

	for line := range strings.SplitSeq(text, "\n") {
		m := specBug.FindStringSubmatch(line)
		if m == nil {
			continue
		}

		if m[2] != "F" {
			return nil, fmt.Errorf("%q: the list holds the items the port fixes (F) only", line)
		}

		n, err := strconv.Atoi(m[1])
		if err != nil {
			return nil, err
		}

		if _, dup := bugs[n]; dup {
			return nil, fmt.Errorf("bug %d is listed twice", n)
		}

		bugs[n] = line
	}

	if len(bugs) == 0 {
		return nil, fmt.Errorf("no bug item in the list")
	}

	return bugs, nil
}

func TestTheVendoredBugListRefusesWhatItCannotTrust(t *testing.T) {
	for name, c := range map[string]struct {
		text, want string
	}{
		"no item":        {"# nothing here\n", "no bug item"},
		"a number twice": {"01. **F. a**\n01. **F. b**\n", "bug 1 is listed twice"},
		"a kept item":    {"01. **F. a**\n02. **K. b**\n", "F) only"},
	} {
		if _, err := fixedBugs(c.text); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: %v, want an error saying %q", name, err, c.want)
		}
	}

	bugs, err := fixedBugs("noise\n01. **F. a**\n07. **F. b**\n")
	if err != nil || len(bugs) != 2 || bugs[7] != "07. **F. b**" {
		t.Errorf("a well-formed list: %v %v", bugs, err)
	}
}

// Every bug number in deviations.json names an item the port fixes (F) in the vendored list, never
// a number the spec lacks or an item it keeps.
func TestEveryDeviationBugNamesAnItemThePortFixes(t *testing.T) {
	text, err := fs.ReadFile(testdata, "spec-bugs.md")
	if err != nil {
		t.Fatal(err)
	}

	bugs, err := fixedBugs(string(text))
	if err != nil {
		t.Fatal(err)
	}

	var deviations map[string]deviation

	decodeFile(t, "deviations.json", &deviations)

	for _, problem := range unfixedBugs(deviations, bugs) {
		t.Error(problem + ": see testdata/spec-bugs.md")
	}
}

// unfixedBugs names each deviation bug number the list does not hold, in the order of the scenarios.
func unfixedBugs(deviations map[string]deviation, bugs map[int]string) []string {
	var problems []string

	for _, name := range slices.Sorted(maps.Keys(deviations)) {
		for _, n := range deviations[name].Bugs {
			if _, found := bugs[n]; !found {
				problems = append(problems, fmt.Sprintf("%s: bug %d is not an item the port fixes (a number the spec lacks, or one it keeps)", name, n))
			}
		}
	}

	return problems
}

func TestADeviationBugOutsideTheListIsReported(t *testing.T) {
	bugs := map[int]string{6: "06. **F. a**", 7: "07. **F. b**"}

	got := unfixedBugs(map[string]deviation{
		"b-scenario": {Bugs: []int{6, 99}},
		"a-scenario": {Bugs: []int{10, 7}},
		"fine":       {Bugs: []int{6, 7}},
		"none":       {},
	}, bugs)

	want := []string{
		"a-scenario: bug 10 is not an item the port fixes (a number the spec lacks, or one it keeps)",
		"b-scenario: bug 99 is not an item the port fixes (a number the spec lacks, or one it keeps)",
	}

	if !slices.Equal(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}

	if extra := unfixedBugs(map[string]deviation{"fine": {Bugs: []int{6}}}, bugs); len(extra) != 0 {
		t.Errorf("a listed number was reported: %q", extra)
	}
}

// Twelve scenarios in a map: an unsorted walk comes out in the wanted order once in 12! runs.
func TestTheReportedProblemsFollowTheScenarioNames(t *testing.T) {
	deviations := map[string]deviation{}

	var want []string

	for _, name := range []string{"a", "b", "c", "d", "e", "f", "g", "h", "i", "j", "k", "l"} {
		deviations[name] = deviation{Bugs: []int{99}}
		want = append(want, name+": bug 99 is not an item the port fixes (a number the spec lacks, or one it keeps)")
	}

	if got := unfixedBugs(deviations, map[int]string{6: "06. **F. a**"}); !slices.Equal(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
}
