package sync

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ggthedev/ospaman/internal/audit"
	"github.com/ggthedev/ospaman/internal/platform"
)

func writeFile(t testing.TB, p, c string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(c), 0o644); err != nil {
		t.Fatal(err)
	}
}

func readFile(t testing.TB, p string) string {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func testEnv(home, sh string) platform.Environment {
	return platform.Environment{OS: "darwin", HomeDir: home, ActiveShell: sh, EUid: 1000, RootPrefix: filepath.Join(home, "root")}
}

func runAudit(env platform.Environment, live ...string) audit.AuditReport {
	return audit.RunAudit(context.Background(), audit.Options{Env: env, LivePath: strings.Join(live, ":")})
}

func without(es []audit.PathEntry, dirs ...string) []audit.PathEntry {
	var out []audit.PathEntry
next:
	for _, e := range es {
		for _, d := range dirs {
			if e.ExpandedDir == d {
				continue next
			}
		}
		out = append(out, e)
	}
	return out
}

// shellCmd describes how to run a script in one installed shell without user rc files.
type shellCmd struct {
	name string
	bin  string
	args []string
}

// installedShells returns every of sh, bash and zsh that can be found.
func installedShells(t testing.TB) []shellCmd {
	t.Helper()
	var out []shellCmd
	if p, err := exec.LookPath("sh"); err == nil {
		out = append(out, shellCmd{"sh", p, nil})
	}
	if p, err := exec.LookPath("bash"); err == nil {
		out = append(out, shellCmd{"bash", p, []string{"--noprofile", "--norc"}})
	}
	if p, err := exec.LookPath("zsh"); err == nil {
		out = append(out, shellCmd{"zsh", p, []string{"-f"}})
	}
	if len(out) == 0 {
		t.Skip("no POSIX shell available")
	}
	return out
}

// runIn executes script with a throwaway HOME and a fixed PATH, returning stdout.
func (s shellCmd) runIn(t testing.TB, home, startPath, script string) string {
	t.Helper()
	args := append(append([]string{}, s.args...), "-c", script)
	cmd := exec.Command(s.bin, args...)
	cmd.Env = []string{"HOME=" + home, "PATH=" + startPath}
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("%s: %v\n%s", s.name, err, out)
	}
	return string(out)
}
