package audit

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

const ttyHelperEnv = "OSPAMAN_TRACE_TTY_HELPER"

// TestTraceHelperWithControllingTerminal is not a test on its own. TestTraceWorksWithAControllingTerminal
// runs it under script(1), which gives the process a controlling terminal like a terminal window does,
// and reads the result it prints.
func TestTraceHelperWithControllingTerminal(t *testing.T) {
	shell := os.Getenv(ttyHelperEnv)
	if shell == "" {
		t.Skip("only runs through TestTraceWorksWithAControllingTerminal")
	}
	home := shortHome(t)
	rc := ".zshrc"
	if shell == "bash" {
		rc = ".bash_profile"
	}
	writeTestFile(t, filepath.Join(home, rc), "true\nexport PATH=\"/opt/traced:$PATH\"\n")

	res := RunShellTrace(context.Background(), traceEnv(home), shell)
	fmt.Printf("TRACE_RESULT status=%s traced=%v\n", res.Status, res.Traced)
}

// The trace starts an interactive login shell. When ospaman itself runs in a terminal, that shell must
// not be left in a background process group of the terminal: the system stops it when it tries to take
// control of the terminal, and only the timeout ends it. Every earlier test ran without a terminal, so
// this went unnoticed and the trace always reported "timed_out" in a real terminal window.
func TestTraceWorksWithAControllingTerminal(t *testing.T) {
	script, err := exec.LookPath("script")
	if err != nil {
		t.Skip("script(1) is not installed")
	}
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	run := "-test.run=^TestTraceHelperWithControllingTerminal$"

	for _, shell := range []string{"zsh", "bash"} {
		t.Run(shell, func(t *testing.T) {
			if _, err := exec.LookPath(shell); err != nil {
				t.Skipf("%s not installed", shell)
			}
			ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
			defer cancel()

			var cmd *exec.Cmd
			if runtime.GOOS == "darwin" {
				cmd = exec.CommandContext(ctx, script, "-q", "/dev/null", exe, run)
			} else {
				cmd = exec.CommandContext(ctx, script, "-qec", exe+" "+run, "/dev/null")
			}
			cmd.Env = append(os.Environ(), ttyHelperEnv+"="+shell)
			out, err := cmd.CombinedOutput()

			var line string
			for l := range strings.SplitSeq(string(out), "\n") {
				if strings.Contains(l, "TRACE_RESULT") {
					line = strings.TrimSpace(l)
				}
			}
			if line == "" {
				t.Skipf("script(1) on this system did not run the helper (%v): %q", err, out)
			}
			if !strings.Contains(line, "status=ok") {
				t.Fatalf("with a controlling terminal the trace reported %q, want status=ok", line)
			}
		})
	}
}
