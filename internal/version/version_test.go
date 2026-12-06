package version

import (
	"strings"
	"testing"
)

func TestInfoContainsVersionAndPlatform(t *testing.T) {
	info := Info()
	if !strings.Contains(info, "ospaman v") {
		t.Fatalf("expected version prefix in %q", info)
	}
	if !strings.Contains(info, Version) {
		t.Fatalf("expected %q in %q", Version, info)
	}
}
