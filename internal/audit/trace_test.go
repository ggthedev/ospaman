package audit

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ggthedev/ospaman/internal/platform"
)

// traceCase is one shell and the rc file its login+interactive start reads.
var traceCases = []struct{ name, shell, rc string }{
	{"zsh", "zsh", ".zshrc"},
	{"bash", "bash", ".bash_profile"},
	{"system-bash", "/bin/bash", ".bash_profile"}, // macOS system bash 3.2 traces to stderr only
}

// shortHome returns a temporary HOME with a short path. bash 3.2 truncates the
// expanded PS4 prefix at about 100 characters, so a long path (such as the
// default t.TempDir()) would lose the line number it is meant to report.
func shortHome(t *testing.T) string {
	t.Helper()
	dir, err := os.MkdirTemp("/tmp", "pe")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	return dir
}

func traceEnv(home string) platform.Environment {
	return platform.Environment{OS: "darwin", HomeDir: home, ActiveShell: "zsh", EUid: 1000}
}

// ISS-013: the trace must yield file/line origins under zsh and bash 3.2.
func TestTraceYieldsOriginsForRCFile(t *testing.T) {
	for _, c := range traceCases {
		t.Run(c.name, func(t *testing.T) {
			if _, err := exec.LookPath(c.shell); err != nil {
				t.Skipf("%s not installed", c.shell)
			}
			if c.shell != "zsh" && os.Geteuid() == 0 {
				t.Skip("bash 4.4+ ignores PS4 from the environment when run as root, so there are no trace markers")
			}
			home := shortHome(t)
			rc := filepath.Join(home, c.rc)
			writeTestFile(t, rc, "true\nexport PATH=\"/opt/traced:$PATH\"\n")

			res := RunShellTrace(context.Background(), traceEnv(home), c.shell)
			if res.Status != TraceOK {
				t.Fatalf("status = %s", res.Status)
			}
			if !res.Traced {
				t.Fatal("no trace markers seen: xtrace output was not captured")
			}
			var found bool
			for _, o := range res.Origins {
				if o.ExpandedDir == "/opt/traced" && o.File == rc && o.Line == 2 {
					found = true
				}
				// Directories inherited from earlier files belong to those files.
				if o.File == rc && o.ExpandedDir != "/opt/traced" {
					t.Errorf("inherited dir %s attributed to %s:%d", o.ExpandedDir, o.File, o.Line)
				}
			}
			if !found {
				t.Fatalf("no origin for /opt/traced at %s:2 in %+v", rc, res.Origins)
			}
		})
	}
}

// ISS-012: a blocking command in a startup file must not hang the tool.
func TestTraceTimeoutIsEnforced(t *testing.T) {
	for _, c := range traceCases[:2] {
		t.Run(c.name, func(t *testing.T) {
			if _, err := exec.LookPath(c.shell); err != nil {
				t.Skipf("%s not installed", c.shell)
			}
			home := shortHome(t)
			writeTestFile(t, filepath.Join(home, c.rc), "/bin/sleep 12\n")

			start := time.Now()
			res := RunShellTrace(context.Background(), traceEnv(home), c.shell)
			if took := time.Since(start); took > 4*time.Second {
				t.Fatalf("trace took %s, limit is 2s", took)
			}
			if res.Status != TraceTimedOut {
				t.Fatalf("status = %s, want %s", res.Status, TraceTimedOut)
			}
		})
	}
}

func TestParseXtraceAttributesOnlyNewDirectories(t *testing.T) {
	trace := "++PE|/etc/zprofile|8|PATH='/usr/bin:/bin'\n" +
		"+PE|/home/u/.zshrc|3|export PATH=/opt/a:/usr/bin:/bin\n" +
		"+PE|/home/u/.zshrc|4|PATH='/opt/b:/opt/a:/usr/bin:/bin'\n" +
		"+PE|/home/u/.zshrc|5|echo PATH=ignored\n"
	origins := parseXtrace(trace, platform.Environment{HomeDir: "/home/u"})
	type fl struct {
		dir  string
		file string
		line int
	}
	var got []fl
	for _, o := range origins {
		got = append(got, fl{o.ExpandedDir, filepath.Base(o.File), o.Line})
	}
	want := []fl{{"/usr/bin", "zprofile", 8}, {"/bin", "zprofile", 8}, {"/opt/a", ".zshrc", 3}, {"/opt/b", ".zshrc", 4}}
	if len(got) != len(want) {
		t.Fatalf("got %+v want %+v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("origin %d: got %+v want %+v", i, got[i], want[i])
		}
	}
}

// The directories a shell starts with (its built-in default, or what it inherited) belong to no
// startup file, so the first traced PATH line must not take the blame for them. On Linux zsh the
// first line to touch PATH is often the user's ~/.zshrc.
func TestParseXtraceFromBaselineDoesNotBlameStartupFiles(t *testing.T) {
	trace := "+PE|/home/u/.zshrc|2|export PATH=/opt/traced:/bin:/usr/bin:/usr/ucb:/usr/local/bin\n"
	baseline := []string{"/bin", "/usr/bin", "/usr/ucb", "/usr/local/bin"}

	origins := parseXtraceFrom(trace, platform.Environment{HomeDir: "/home/u"}, baseline)
	if len(origins) != 1 || origins[0].ExpandedDir != "/opt/traced" || origins[0].Line != 2 {
		t.Fatalf("want only /opt/traced at .zshrc:2, got %+v", origins)
	}

	// With no baseline the old behaviour stays: everything on the line is attributed to it.
	if got := parseXtrace(trace, platform.Environment{HomeDir: "/home/u"}); len(got) != 5 {
		t.Fatalf("without a baseline want 5 origins, got %d", len(got))
	}
}

// A trace that cannot attribute anything must say so rather than show a bare "ok".
func TestRunAuditWarnsWhenTraceTimesOut(t *testing.T) {
	if _, err := exec.LookPath("zsh"); err != nil {
		t.Skip("zsh not installed")
	}
	home := shortHome(t)
	writeTestFile(t, filepath.Join(home, ".zshrc"), "/bin/sleep 12\n")
	env := platform.Environment{OS: "darwin", HomeDir: home, ActiveShell: "zsh", EUid: 1000}

	start := time.Now()
	rep := RunAudit(context.Background(), Options{Env: env, LivePath: "/usr/bin", EnableTrace: true})
	if time.Since(start) > 4*time.Second {
		t.Fatal("audit blocked on the startup file")
	}
	if rep.TraceStatus != TraceTimedOut {
		t.Fatalf("TraceStatus = %s", rep.TraceStatus)
	}
	var warned bool
	for _, w := range rep.Warnings {
		warned = warned || strings.Contains(w, "trace timed out")
	}
	if !warned {
		t.Fatalf("no timeout warning in %q", rep.Warnings)
	}
}

// The managed path.sh is read by the static parser; the trace must not add a second,
// misleading origin pointing inside its helper functions.
func TestTraceOriginsInsideManagedScriptAreIgnored(t *testing.T) {
	if _, err := exec.LookPath("zsh"); err != nil {
		t.Skip("zsh not installed")
	}
	home := shortHome(t)
	env := platform.Environment{OS: "darwin", HomeDir: home, ActiveShell: "zsh", EUid: 1000}
	managed := platform.ManagedScriptPath(env)
	writeTestFile(t, managed, "PATH=\"/opt/x:$PATH\"\nexport PATH\n")
	writeTestFile(t, filepath.Join(home, ".zshrc"), ". \""+managed+"\"\n")

	rep := RunAudit(context.Background(), Options{Env: env, LivePath: "/opt/x:/usr/bin", EnableTrace: true})
	for _, e := range rep.Entries {
		for _, o := range e.Origins {
			if o.File == managed && o.Kind == OriginShellTrace {
				t.Fatalf("trace origin inside path.sh leaked into %s: %+v", e.ExpandedDir, o)
			}
		}
	}
}
