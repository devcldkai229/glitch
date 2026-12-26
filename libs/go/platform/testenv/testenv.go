// Package testenv decides what an integration test does when a container it
// needs cannot start (DRIFT-16): skip on a developer machine, fail in CI so a
// missing Docker daemon can never turn a red suite into a silent pass.
package testenv

import (
	"os"
	"strings"
	"testing"
)

// Required reports whether container-backed tests must run: GitHub Actions
// sets CI=true; GLITCH_REQUIRE_DOCKER=1 opts a local run in.
func Required() bool {
	if v := strings.ToLower(os.Getenv("GLITCH_REQUIRE_DOCKER")); v == "1" || v == "true" {
		return true
	}
	return strings.EqualFold(os.Getenv("CI"), "true")
}

// Unavailable skips the test, or fails it when Required() is true.
func Unavailable(t testing.TB, what string, err error) {
	t.Helper()
	if Required() {
		t.Fatalf("%s unavailable (CI requires it): %v", what, err)
	}
	t.Skipf("%s unavailable: %v", what, err)
}
