package platform

import (
	"os"
	"path/filepath"
	"testing"
)

func TestToPortableHomeAndExpandHome(t *testing.T) {
	home := "/Users/alice"
	cases := []struct {
		input    string
		portable string
		expanded string
	}{
		{"/Users/alice/.local/bin", "$HOME/.local/bin", "/Users/alice/.local/bin"},
		{"~/.cargo/bin", "$HOME/.cargo/bin", "/Users/alice/.cargo/bin"},
		{"/opt/homebrew/bin", "/opt/homebrew/bin", "/opt/homebrew/bin"},
		{"/Users/alice", "$HOME", "/Users/alice"},
	}

	for _, tc := range cases {
		if got := ToPortableHome(tc.input, home); got != tc.portable {
			t.Errorf("ToPortableHome(%q) = %q, want %q", tc.input, got, tc.portable)
		}
		if got := ExpandHome(tc.portable, home); got != tc.expanded {
			t.Errorf("ExpandHome(%q) = %q, want %q", tc.portable, got, tc.expanded)
		}
	}
}

func TestDiscoverStartupFilesDarwinAndLinux(t *testing.T) {
	root := t.TempDir()
	home := filepath.Join(root, "home")
	if err := os.MkdirAll(home, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, "etc/paths.d"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "etc/paths.d/10-go"), []byte("/usr/local/go/bin\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(home, ".zshrc"), []byte("export PATH=\"$HOME/bin:$PATH\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	env := Environment{
		OS:          "darwin",
		HomeDir:     home,
		ActiveShell: "zsh",
		RootPrefix:  root,
		EUid:        1000,
	}

	files := DiscoverStartupFiles(env, "zsh")
	if len(files) == 0 {
		t.Fatal("expected discovered startup files")
	}

	foundPathsD := false
	foundZshrc := false
	for _, f := range files {
		if filepath.Base(f.Path) == "10-go" {
			foundPathsD = true
			if !f.RootOnly || !f.IsSystem {
				t.Errorf("expected 10-go to be RootOnly & IsSystem, got %+v", f)
			}
		}
		if f.Path == filepath.Join(home, ".zshrc") {
			foundZshrc = true
			if !f.Exists || !f.Writable || f.RootOnly {
				t.Errorf("expected .zshrc to be existing & writable, got %+v", f)
			}
		}
	}
	if !foundPathsD || !foundZshrc {
		t.Fatalf("missing expected files: foundPathsD=%v foundZshrc=%v", foundPathsD, foundZshrc)
	}

	targets := DefaultSyncTargets(env)
	if len(targets) != 1 || targets[0].Path != filepath.Join(home, ".zshrc") {
		t.Fatalf("expected only existing .zshrc in DefaultSyncTargets, got %+v", targets)
	}
}
