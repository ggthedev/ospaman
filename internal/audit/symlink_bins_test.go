package audit

import (
	"os"
	"path/filepath"
	"testing"
)

func mkExec(t *testing.T, p string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
}

// ISS-019: symlinks to executables count as binaries, in the count and in collisions.
func TestSymlinkedExecutablesAreCounted(t *testing.T) {
	root := t.TempDir()
	real := filepath.Join(root, "real", "tool")
	mkExec(t, real)
	plain := filepath.Join(root, "plain.txt")
	if err := os.WriteFile(plain, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	bin := filepath.Join(root, "bin")
	if err := os.MkdirAll(filepath.Join(root, "subdir"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(bin, 0o755); err != nil {
		t.Fatal(err)
	}
	links := map[string]string{
		"tool":    real,                          // counts
		"broken":  filepath.Join(root, "nope"),   // dangling: does not count
		"text":    plain,                         // not executable: does not count
		"dirlink": filepath.Join(root, "subdir"), // directory: does not count
	}
	for name, target := range links {
		if err := os.Symlink(target, filepath.Join(bin, name)); err != nil {
			t.Fatal(err)
		}
	}
	_, count, _ := inspectDir(bin, false, false)
	if count != 1 {
		t.Fatalf("exec count = %d, want 1", count)
	}
}

func TestCollisionScanAgreesWithBinaryCount(t *testing.T) {
	root := t.TempDir()
	real := filepath.Join(root, "real", "tool")
	mkExec(t, real)
	a, b := filepath.Join(root, "a"), filepath.Join(root, "b")
	for _, d := range []string{a, b} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink(real, filepath.Join(a, "tool")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(root, "missing"), filepath.Join(a, "ghost")); err != nil {
		t.Fatal(err)
	}
	mkExec(t, filepath.Join(b, "tool"))
	mkExec(t, filepath.Join(b, "ghost"))

	cols := findShadowCollisions([]PathEntry{
		{ExpandedDir: a, Status: StatusOK},
		{ExpandedDir: b, Status: StatusOK},
	})
	if len(cols) != 1 || cols[0].CommandName != "tool" {
		t.Fatalf("collisions = %+v (a dangling link must not shadow anything)", cols)
	}
}
