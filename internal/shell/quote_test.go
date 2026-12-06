package shell

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/ggthedev/ospaman/internal/audit"
)

var hostileDirs = []string{
	`/tmp/x$(touch "$HOME/marker")`,
	"/tmp/x`touch $HOME/marker`",
	`/tmp/has"quote`,
	"/tmp/it's",
	"/tmp/with space",
	`/tmp/back\slash`,
	"/tmp/semi;touch $HOME/marker",
}

func shells(t *testing.T) map[string][]string {
	t.Helper()
	out := map[string][]string{}
	for name, args := range map[string][]string{"sh": nil, "bash": {"--noprofile", "--norc"}, "zsh": {"-f"}} {
		if p, err := exec.LookPath(name); err == nil {
			out[p] = args
		}
	}
	if len(out) == 0 {
		t.Skip("no shell available")
	}
	return out
}

func runSourced(t *testing.T, bin string, args []string, home, file string) string {
	t.Helper()
	cmd := exec.Command(bin, append(append([]string{}, args...), "-c", `. "$1"; printf %s "$PATH"`, "sh", file)...)
	cmd.Env = []string{"HOME=" + home, "PATH=/usr/bin"}
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("%s: %v\n%s", bin, err, out)
	}
	return string(out)
}

// ISS-010: the file the wrapper sources must treat directory names as data.
func TestApplyFileTreatsDirectoryNamesAsData(t *testing.T) {
	for _, dir := range hostileDirs {
		home := t.TempDir()
		file := filepath.Join(home, "apply.sh")
		t.Setenv("OSPAMAN_APPLY_FILE", file)
		if err := WriteApplyFile([]audit.PathEntry{{ExpandedDir: dir}, {ExpandedDir: "/usr/bin"}}); err != nil {
			t.Fatal(err)
		}
		for bin, args := range shells(t) {
			if got, want := runSourced(t, bin, args, home, file), dir+":/usr/bin"; got != want {
				t.Errorf("%s %q: PATH=%q want %q", filepath.Base(bin), dir, got, want)
			}
			if _, err := os.Stat(filepath.Join(home, "marker")); err == nil {
				t.Fatalf("%s: command inside %q was executed", bin, dir)
			}
		}
	}
}

func TestExportCommandTreatsDirectoryNamesAsData(t *testing.T) {
	for _, dir := range hostileDirs {
		home := t.TempDir()
		file := filepath.Join(home, "cmd.sh")
		if err := os.WriteFile(file, []byte(ExportCommand(dir+":/usr/bin")+"\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		for bin, args := range shells(t) {
			if got, want := runSourced(t, bin, args, home, file), dir+":/usr/bin"; got != want {
				t.Errorf("%s %q: PATH=%q want %q", filepath.Base(bin), dir, got, want)
			}
		}
		if _, err := os.Stat(filepath.Join(home, "marker")); err == nil {
			t.Fatalf("command inside %q was executed", dir)
		}
	}
}
