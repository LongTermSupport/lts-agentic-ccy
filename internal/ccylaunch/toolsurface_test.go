package ccylaunch

import (
	"slices"
	"strings"
	"testing"
)

func mustSurface(t *testing.T, class string) surface {
	t.Helper()

	s, err := surfaceOf(class)
	if err != nil {
		t.Fatal(err)
	}

	return s
}

func TestClassFlagIsDerivedFromTheTable(t *testing.T) {
	t.Parallel()

	if got := mustSurface(t, "A").Flag(); !slices.Equal(got, []string{"--disallowedTools", "Edit,Write,NotebookEdit"}) {
		t.Fatalf("class A flag = %q", got)
	}

	if got := mustSurface(t, "B").Flag(); got[1] != "Bash,Edit,Write,NotebookEdit" {
		t.Fatalf("class B flag = %q", got)
	}
}

func TestUnknownClassIsRefusedNamingTheKnownOnes(t *testing.T) {
	t.Parallel()

	_, err := surfaceOf("C")
	if err == nil || !strings.Contains(err.Error(), "A, B") {
		t.Fatalf("surfaceOf(C) = %v", err)
	}
}

// Assertion 1: the flag exists in the CLI the image holds.
func TestAssertFlagExistsFailsWhenTheHelpLacksIt(t *testing.T) {
	t.Parallel()

	if err := assertFlagExists("  --disallowedTools <tools...>  Deny"); err != nil {
		t.Fatalf("a help with the flag = %v", err)
	}

	if err := assertFlagExists("  --allowedTools <tools...>"); err == nil {
		t.Fatal("a help without --disallowedTools passed")
	}
}

// Assertion 2: the observed set is the declared set, a diff both ways.
func TestAssertObservedIsASetDiffNotAnAbsenceCheck(t *testing.T) {
	t.Parallel()

	a := mustSurface(t, "A")
	declared := []string{"Bash", "Read", "Glob"}

	if err := a.AssertObserved([]string{"Read", "Bash", "Glob"}, declared); err != nil {
		t.Fatalf("the declared set = %v", err)
	}

	err := a.AssertObserved([]string{"Bash", "Read", "Glob", "Patch"}, declared)
	if err == nil || !strings.Contains(err.Error(), "Patch") {
		t.Fatalf("an unexpected tool = %v, want it named", err)
	}

	err = a.AssertObserved([]string{"Bash", "Read"}, declared)
	if err == nil || !strings.Contains(err.Error(), "Glob") {
		t.Fatalf("a missing tool = %v, want it named", err)
	}
}

// Assertion 3: Bash is present for class A, whatever the declared set says.
func TestAssertObservedRequiresBashForClassA(t *testing.T) {
	t.Parallel()

	err := mustSurface(t, "A").AssertObserved([]string{"Read"}, []string{"Read"})
	if err == nil || !strings.Contains(err.Error(), "Bash") {
		t.Fatalf("class A without Bash = %v", err)
	}

	if err = mustSurface(t, "B").AssertObserved([]string{"Read"}, []string{"Read"}); err != nil {
		t.Fatalf("class B has no Bash by design = %v", err)
	}
}

// Assertion 4: a class denies no MCP tool by name, and class A never denies Bash.
func TestAssertTableRefusesAnMCPNameAndABashDenialInClassA(t *testing.T) {
	t.Parallel()

	if err := assertTable(surface{Class: "A", Denied: []string{"Edit", "mcp__srv__write"}}); err == nil {
		t.Fatal("an mcp__ name in a denylist passed")
	}

	if err := assertTable(surface{Class: "A", Denied: []string{"Bash"}}); err == nil {
		t.Fatal("class A denying Bash passed")
	}

	if err := assertTable(surface{Class: "B", Denied: []string{"Bash", "Edit"}}); err != nil {
		t.Fatalf("class B denying Bash = %v", err)
	}

	for _, s := range surfaces {
		if err := assertTable(s); err != nil {
			t.Fatalf("the shipped table fails its own assertion: %v", err)
		}
	}
}

func TestParseToolNamesReadsOneNamePerLine(t *testing.T) {
	t.Parallel()

	got := parseToolNames("Bash\n# a comment\n\n Read \nGlob\n")
	if !slices.Equal(got, []string{"Bash", "Read", "Glob"}) {
		t.Fatalf("parseToolNames = %q", got)
	}
}
