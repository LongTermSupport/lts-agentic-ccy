//go:build !race

package difftest

// raceBuild says whether this test binary, which is every stand-in too, carries the race detector.
const raceBuild = false
