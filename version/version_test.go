package version_test

import (
	"testing"

	"github.com/LongTermSupport/lts-agentic-ccy/version"
)

func TestStringIsDevelopmentWhenNoReleaseIsLinkedIn(t *testing.T) {
	t.Parallel()

	if got := version.String(); got != "development" {
		t.Fatalf("String() = %q, want %q for a build with no release linked in", got, "development")
	}
}

func TestStringNamesTheReleaseOfAReleaseBuild(t *testing.T) {
	t.Parallel()

	if got := version.Of("v0.1.0"); got != "v0.1.0" {
		t.Fatalf("Of(%q) = %q, want the release itself", "v0.1.0", got)
	}

	if got := version.Of(""); got != "development" {
		t.Fatalf("Of(%q) = %q, want %q", "", got, "development")
	}
}
