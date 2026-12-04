// Package version names the ccy release a binary was built from.
//
// A release build links the tag in with
// -ldflags "-X github.com/LongTermSupport/lts-agentic-ccy/version.release=vX.Y.Z"; any other build
// reports itself as a development build, so a binary never claims a release it is not.
package version

// release is set at link time by a release build, and is empty otherwise.
var release string

// development is what a build with no release linked in reports.
const development = "development"

// String returns the release this binary was built from, or "development".
func String() string {
	return Of(release)
}

// Of returns the name a build linked with the given release reports.
func Of(linked string) string {
	if linked == "" {
		return development
	}

	return linked
}
