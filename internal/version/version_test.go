package version

import "testing"

// --version prints the name and the version and nothing else: no commit, build time or platform.
func TestInfoIsOnlyNameAndVersion(t *testing.T) {
	old := Version
	t.Cleanup(func() { Version = old })
	Version = "0.1.1"

	if got, want := Info(), "ospaman v0.1.1"; got != want {
		t.Fatalf("Info() = %q, want %q", got, want)
	}
}
