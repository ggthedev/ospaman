package main

import (
	"bytes"
	"strings"
	"testing"

	"github.com/ggthedev/ospaman/internal/audit"
)

func TestWriteAuditText(t *testing.T) {
	report := audit.AuditReport{
		OS:          "darwin",
		ActiveShell: "zsh",
		TraceStatus: "ok",
		Entries: []audit.PathEntry{
			{
				Index:  0,
				RawDir: "/opt/homebrew/bin",
				Status: audit.StatusOK,
				Origins: []audit.Origin{
					{File: "/Users/test/.zprofile", Line: 3, Kind: audit.OriginStaticAssign},
				},
			},
			{
				Index:  1,
				RawDir: "/usr/local/bin",
				Status: audit.StatusOK,
				Origins: []audit.Origin{
					{Kind: audit.OriginRuntime},
				},
			},
			{
				Index:  2,
				RawDir: "/missing/dir",
				Status: audit.StatusMissing,
			},
		},
		Collisions: []audit.ShadowCollision{
			{
				CommandName:  "python3",
				WinnerDir:    "/opt/homebrew/bin",
				ShadowedDirs: []string{"/usr/bin"},
			},
		},
		Warnings: []string{"drift detected"},
	}

	var buf bytes.Buffer
	writeAuditText(&buf, report)
	out := buf.String()

	checks := []string{
		"ospaman audit (darwin/zsh, trace=ok)",
		"[OK     ] /opt/homebrew/bin",
		"/Users/test/.zprofile:3 (static_assign)",
		"[OK     ] /usr/local/bin",
		"<- runtime",
		"[MISSING] /missing/dir",
		"<- inherited",
		"Shadowed Commands (1):",
		"python3          winner=/opt/homebrew/bin shadowed=/usr/bin",
		"Warnings:",
		"  ! drift detected",
	}
	for _, want := range checks {
		if !strings.Contains(out, want) {
			t.Errorf("output missing %q\ngot:\n%s", want, out)
		}
	}
}

// ISS-029: drift is computed for --audit, so the text report must show it.
func TestWriteAuditTextShowsShellDrift(t *testing.T) {
	var buf bytes.Buffer
	writeAuditText(&buf, audit.AuditReport{
		OS: "darwin", ActiveShell: "zsh", TraceStatus: "ok",
		Drift: audit.ShellDrift{OnlyInZsh: []string{"/opt/z"}, OnlyInBash: []string{"/opt/b1", "/opt/b2"}},
	})
	out := buf.String()
	for _, want := range []string{"Shell drift", "only in zsh", "/opt/z", "only in bash", "/opt/b1", "/opt/b2"} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in:\n%s", want, out)
		}
	}
}

func TestWriteAuditTextOmitsDriftSectionWhenThereIsNone(t *testing.T) {
	var buf bytes.Buffer
	writeAuditText(&buf, audit.AuditReport{OS: "darwin", ActiveShell: "zsh", TraceStatus: "ok"})
	if strings.Contains(buf.String(), "Shell drift") {
		t.Fatalf("unexpected drift section:\n%s", buf.String())
	}
}

// ISS-011: the trace runs the user's real startup files and the help must say so.
func TestUsageDoesNotCallTheTraceSandboxed(t *testing.T) {
	if strings.Contains(strings.ToLower(noTraceHelp), "sandbox") {
		t.Fatalf("flag help still claims a sandbox: %q", noTraceHelp)
	}
	if !strings.Contains(noTraceHelp, "startup files") {
		t.Fatalf("flag help should say the trace runs the startup files: %q", noTraceHelp)
	}
}
