package audit

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/ggthedev/ospaman/internal/platform"
)

func TestStaticParserAndAudit(t *testing.T) {
	root := t.TempDir()
	home := filepath.Join(root, "home")
	binA := filepath.Join(home, "bin")
	binB := filepath.Join(home, ".local/bin")
	venvBin := filepath.Join(home, "proj/.venv/bin")
	cargoEnv := filepath.Join(home, ".cargo/env")

	for _, d := range []string{binA, binB, venvBin, filepath.Dir(cargoEnv), filepath.Join(root, "etc/paths.d")} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}

	// Create colliding executable `mytool` in both binA and binB.
	for _, d := range []string{binA, binB} {
		if err := os.WriteFile(filepath.Join(d, "mytool"), []byte("#!/bin/sh\n"), 0o755); err != nil {
			t.Fatal(err)
		}
	}

	if err := os.WriteFile(filepath.Join(root, "etc/paths"), []byte("/usr/bin\n/bin\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(cargoEnv, []byte("export PATH=\"$HOME/.local/bin:$PATH\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	zshrc := filepath.Join(home, ".zshrc")
	zshrcContent := "export PATH=\"$HOME/bin:$PATH\"\nsource \"$HOME/.cargo/env\"\n"
	if err := os.WriteFile(zshrc, []byte(zshrcContent), 0o644); err != nil {
		t.Fatal(err)
	}

	env := platform.Environment{
		OS:          "darwin",
		HomeDir:     home,
		ActiveShell: "zsh",
		RootPrefix:  root,
		EUid:        1000,
	}

	livePath := venvBin + ":" + binA + ":" + binB + ":" + binA + ":/nonexistent/dir"
	report := RunAudit(context.Background(), Options{
		Env:         env,
		LivePath:    livePath,
		EnableTrace: false,
	})

	if len(report.Entries) != 5 {
		t.Fatalf("expected 5 entries, got %d", len(report.Entries))
	}

	// 1st entry: venvBin should be tagged [runtime]
	if !report.Entries[0].IsRuntimeOnly || report.Entries[0].Status != StatusRuntimeOnly {
		t.Errorf("expected venvBin to be RuntimeOnly, got %+v", report.Entries[0])
	}
	// 2nd entry: binA should be traced to .zshrc
	if len(report.Entries[1].Origins) == 0 || report.Entries[1].Origins[0].File != zshrc {
		t.Errorf("expected binA origin from .zshrc, got %+v", report.Entries[1].Origins)
	}
	// 3rd entry: binB should be traced via recursive source to .cargo/env
	if len(report.Entries[2].Origins) == 0 || report.Entries[2].Origins[0].File != cargoEnv {
		t.Errorf("expected binB origin from .cargo/env, got %+v", report.Entries[2].Origins)
	}
	// 4th entry: duplicate binA
	if !report.Entries[3].IsDuplicate || report.Entries[3].Status != StatusDuplicate {
		t.Errorf("expected 4th entry to be Duplicate, got %+v", report.Entries[3])
	}
	// 5th entry: missing dir
	if report.Entries[4].Status != StatusMissing {
		t.Errorf("expected 5th entry to be Missing, got %+v", report.Entries[4])
	}

	// Shadow collision check for `mytool`
	foundCollision := false
	for _, c := range report.Collisions {
		if c.CommandName == "mytool" && c.WinnerDir == binA && len(c.ShadowedDirs) == 1 && c.ShadowedDirs[0] == binB {
			foundCollision = true
		}
	}
	if !foundCollision {
		t.Errorf("expected shadow collision for mytool, got %+v", report.Collisions)
	}
}
