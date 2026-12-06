package audit

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/ggthedev/ospaman/internal/platform"
)

// traceTimeout bounds how long the traced shell may run, including any
// processes it started.
const traceTimeout = 2 * time.Second

// TraceResult holds the output of a login+interactive shell trace.
type TraceResult struct {
	ShellPath []string
	Origins   []Origin
	Status    TraceStatus
	// Traced reports whether any xtrace output was captured. When false the
	// shell ran but gave no file/line information, so origins come only from
	// static parsing.
	Traced bool
}

// RunShellTrace starts a login+interactive shell with xtrace enabled and reads
// back the resulting $PATH and the file and line that introduced each directory.
//
// The trace is NOT sandboxed: the shell runs your real startup files, with only
// the environment variables reduced. Anything those files do (start agents, call
// the network, write files) happens during the trace. The shell runs in its own
// process group and is killed, with everything it started, after traceTimeout.
func RunShellTrace(ctx context.Context, env platform.Environment, shell string) TraceResult {
	bin, err := exec.LookPath(shell)
	if err != nil {
		return TraceResult{Status: TraceFailed}
	}

	traceFile, err := os.CreateTemp("", "ospaman-trace-*")
	if err != nil {
		return TraceResult{Status: TraceFailed}
	}
	tracePath := traceFile.Name()
	defer os.Remove(tracePath)

	tctx, cancel := context.WithTimeout(ctx, traceTimeout)
	defer cancel()

	// zsh and bash >= 4.1 honour *_XTRACEFD; bash 3.2 and others write xtrace to
	// stderr. Both are read back, so every shell yields origins.
	xtraceEnv := "BASH_XTRACEFD=3"
	ps4 := "+PE|${BASH_SOURCE[0]}|${LINENO}|"
	if filepath.Base(shell) == "zsh" {
		xtraceEnv = "ZSH_XTRACEFD=3"
		ps4 = "+PE|%x|%I|"
	}

	childEnv := []string{
		"HOME=" + env.HomeDir,
		"USER=" + os.Getenv("USER"),
		"SHELL=" + bin,
		"TERM=dumb",
		"NO_COLOR=1",
		"POWERLEVEL9K_INSTANT_PROMPT=off",
		"ZSH_DISABLE_COMPFIX=true",
		"PS4=" + ps4,
		xtraceEnv,
	}
	// What the shell starts with before any startup file runs: its built-in default PATH or what it
	// inherits. It is nobody's doing, so it is not attributed to the first file that rewrites PATH.
	baseline := startupPath(tctx, bin, shell, childEnv)

	cmd := exec.CommandContext(tctx, bin, "-l", "-i", "-x", "-c", `printf '\n__PE_PATH__=%s\n' "$PATH"`)
	cmd.ExtraFiles = []*os.File{traceFile} // fd 3
	cmd.Env = childEnv
	// A new session: the shell is interactive (-i), and one left in a background process group of
	// ospaman's terminal is stopped by the system when it tries to take control of that terminal, so
	// the trace would always run into its timeout. The session leader is also the process group leader,
	// so killing -pid still ends the shell and everything it started.
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
	cmd.WaitDelay = 500 * time.Millisecond

	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	runErr := cmd.Run()
	_ = traceFile.Close()

	if errors.Is(tctx.Err(), context.DeadlineExceeded) {
		return TraceResult{Status: TraceTimedOut}
	}

	shellPath := parseMarkedPath(stdout.String())
	if len(shellPath) == 0 && runErr != nil {
		return TraceResult{Status: TraceFailed}
	}

	fdTrace, _ := os.ReadFile(tracePath)
	all := string(fdTrace) + "\n" + stderr.String()
	return TraceResult{
		ShellPath: shellPath,
		Origins:   parseXtraceFrom(all, env, baseline),
		Status:    TraceOK,
		Traced:    strings.Contains(all, "+PE|"),
	}
}

// startupPath returns the PATH a shell has with no startup files at all. zsh still reads
// /etc/zshenv; the directories it sets are attributed statically.
func startupPath(ctx context.Context, bin, shell string, environ []string) []string {
	args := []string{"--noprofile", "--norc", "-c", `printf %s "$PATH"`}
	if filepath.Base(shell) == "zsh" {
		args = []string{"-f", "-c", `printf %s "$PATH"`}
	}
	cmd := exec.CommandContext(ctx, bin, args...)
	cmd.Env = environ
	out, err := cmd.Output()
	if err != nil {
		return nil
	}
	return splitNonEmptyPath(string(out))
}

func parseMarkedPath(out string) []string {
	for _, line := range strings.Split(out, "\n") {
		if strings.HasPrefix(line, "__PE_PATH__=") {
			raw := strings.TrimPrefix(line, "__PE_PATH__=")
			return splitNonEmptyPath(raw)
		}
	}
	return nil
}

func splitNonEmptyPath(raw string) []string {
	parts := strings.Split(raw, ":")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if p != "" {
			out = append(out, p)
		}
	}
	return out
}

// parseXtrace turns xtrace lines into origins. A traced PATH assignment shows
// the whole expanded value, so only directories that were not already present
// after the previous assignment are attributed to it.
func parseXtrace(traceData string, env platform.Environment) []Origin {
	return parseXtraceFrom(traceData, env, nil)
}

// parseXtraceFrom is parseXtrace for a shell that started with the given PATH directories: those
// are already known, so no traced line is credited with introducing them.
func parseXtraceFrom(traceData string, env platform.Environment, baseline []string) []Origin {
	var origins []Origin
	known := make(map[string]bool, len(baseline))
	for _, d := range baseline {
		known[d] = true
	}
	scanner := bufio.NewScanner(strings.NewReader(traceData))
	scanner.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)
	for scanner.Scan() {
		line := scanner.Text()
		// Nested levels repeat the leading + ("++PE|"), so match anywhere.
		idx := strings.Index(line, "+PE|")
		if idx < 0 {
			continue
		}
		parts := strings.SplitN(line[idx:], "|", 4)
		if len(parts) < 4 {
			continue
		}
		file := parts[1]
		lineNo, err := strconv.Atoi(parts[2])
		if err != nil || file == "" || file == "zsh" || file == "bash" {
			continue
		}
		stmt := strings.TrimSpace(parts[3])
		m := reExportPath.FindStringSubmatch(stmt)
		if len(m) != 2 {
			continue
		}
		segs := splitPathExpr(unquote(m[1]))
		now := make(map[string]bool, len(segs))
		for _, seg := range segs {
			if isPathVarRef(seg) || strings.Contains(seg, "$") {
				continue
			}
			now[seg] = true
			if known[seg] {
				continue
			}
			origins = append(origins, Origin{
				File:         file,
				Line:         lineNo,
				EndLine:      lineNo,
				Kind:         OriginShellTrace,
				Op:           inferOp(segs),
				RawStatement: stmt,
				RawSegment:   platform.ToPortableHome(seg, env.HomeDir),
				ExpandedDir:  seg,
				Editable:     false,
				RootOnly:     strings.HasPrefix(file, "/etc/") || strings.HasPrefix(file, "/usr/"),
				SegmentCount: countNonVarSegs(segs),
				Note:         "traced",
			})
		}
		known = now
	}
	return origins
}
