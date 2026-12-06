// Command ospaman provides an interactive TUI and CLI for auditing, editing,
// and synchronizing $PATH across macOS and Linux shell startup files.
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/ggthedev/ospaman/internal/audit"
	"github.com/ggthedev/ospaman/internal/platform"
	"github.com/ggthedev/ospaman/internal/shell"
	"github.com/ggthedev/ospaman/internal/sync"
	"github.com/ggthedev/ospaman/internal/tui"
	"github.com/ggthedev/ospaman/internal/version"
)

// noTraceHelp is shown for --no-trace. The trace starts a login+interactive shell, so it
// executes the user's real startup files (with a reduced environment, nothing more).
const noTraceHelp = "Skip the shell trace. The trace starts your login+interactive shell, which runs your real startup files (and anything they do) for up to 2s"

func main() {
	var (
		flagAudit   = flag.Bool("audit", false, "Print non-interactive PATH audit report and exit")
		flagJSON    = flag.Bool("json", false, "Output audit report as JSON (use with --audit)")
		flagNoTrace = flag.Bool("no-trace", false, noTraceHelp)
		flagRestore = flag.String("restore", "", "Restore a backup by ID (or 'list' to show backups)")
		flagVersion = flag.Bool("version", false, "Print version information and exit")
		flagVShort  = flag.Bool("v", false, "Print version information and exit")
	)

	flag.Usage = func() {
		fmt.Fprintf(os.Stderr, `ospaman — interactive macOS & Linux $PATH auditor and sync editor

Usage:
  ospaman                         Launch interactive TUI
  ospaman --audit [--json]        Print $PATH origin & collision audit
  ospaman init <zsh|bash>         Emit shell wrapper for live current-shell apply
  ospaman --restore <id|list>     List or restore timestamped config backups
  ospaman --version               Show version and build metadata

Flags:
`)
		flag.PrintDefaults()
	}
	flag.Parse()

	if *flagVersion || *flagVShort {
		fmt.Println(version.Info())
		return
	}

	args := flag.Args()
	if len(args) >= 1 && args[0] == "init" {
		if len(args) < 2 {
			fmt.Fprintln(os.Stderr, "usage: ospaman init <zsh|bash>")
			os.Exit(2)
		}
		script, err := shell.InitScript(args[1])
		if err != nil {
			fmt.Fprintln(os.Stderr, "error:", err)
			os.Exit(1)
		}
		fmt.Print(script)
		return
	}

	env := platform.CurrentEnv()

	if *flagRestore != "" {
		if *flagRestore == "list" {
			recs, err := sync.ListBackups(env)
			if err != nil {
				fmt.Fprintln(os.Stderr, "error:", err)
				os.Exit(1)
			}
			for _, r := range recs {
				fmt.Printf("%s  (%s, %d file(s))\n", r.ID, r.Timestamp, len(r.Files))
			}
			return
		}
		snapshot, err := sync.RestoreBackup(env, *flagRestore)
		if err != nil {
			fmt.Fprintln(os.Stderr, "restore error:", err)
			os.Exit(1)
		}
		fmt.Println("Restored backup:", *flagRestore)
		fmt.Println("Files as they were before the restore were saved as backup:", snapshot)
		return
	}

	auditOpts := audit.Options{
		Env:         env,
		LivePath:    os.Getenv("PATH"),
		EnableTrace: !*flagNoTrace,
		CheckDrift:  *flagAudit,
	}
	report := audit.RunAudit(context.Background(), auditOpts)

	if *flagAudit {
		if *flagJSON {
			enc := json.NewEncoder(os.Stdout)
			enc.SetIndent("", "  ")
			_ = enc.Encode(report)
			return
		}
		printAuditText(report)
		return
	}

	model := tui.NewModel(env, report).WithAuditOptions(auditOpts)
	p := tea.NewProgram(model, tea.WithAltScreen())
	finalModel, err := p.Run()
	if err != nil {
		fmt.Fprintln(os.Stderr, "TUI error:", err)
		os.Exit(1)
	}

	if fm, ok := finalModel.(tui.Model); ok {
		if appliedPath, applied := fm.AppliedPath(); applied && os.Getenv("OSPAMAN_APPLY_FILE") == "" {
			fmt.Printf("\nConfig files updated. To update your current shell session immediately, run:\n  %s\n", shell.ExportCommand(appliedPath))
		}
	}
}

func printAuditText(r audit.AuditReport) {
	writeAuditText(os.Stdout, r)
}

func writeAuditText(w io.Writer, r audit.AuditReport) {
	fmt.Fprintf(w, "ospaman audit (%s/%s, trace=%s)\n\n", r.OS, r.ActiveShell, r.TraceStatus)
	for _, e := range r.Entries {
		origin := "inherited"
		if len(e.Origins) > 0 {
			o := e.Origins[0]
			if o.File != "" {
				origin = fmt.Sprintf("%s:%d (%s)", o.File, o.Line, o.Kind)
			} else {
				origin = string(o.Kind)
			}
		}
		fmt.Fprintf(w, "%2d. [%-7s] %-40s <- %s\n", e.Index, e.Status, e.RawDir, origin)
	}
	if len(r.Collisions) > 0 {
		fmt.Fprintf(w, "\nShadowed Commands (%d):\n", len(r.Collisions))
		limit := min(10, len(r.Collisions))
		for _, c := range r.Collisions[:limit] {
			fmt.Fprintf(w, "  %-16s winner=%s shadowed=%s\n", c.CommandName, c.WinnerDir, strings.Join(c.ShadowedDirs, ", "))
		}
	}
	if len(r.Drift.OnlyInZsh) > 0 || len(r.Drift.OnlyInBash) > 0 {
		fmt.Fprintln(w, "\nShell drift (login shells compared):")
		if len(r.Drift.OnlyInZsh) > 0 {
			fmt.Fprintf(w, "  only in zsh:  %s\n", strings.Join(r.Drift.OnlyInZsh, ", "))
		}
		if len(r.Drift.OnlyInBash) > 0 {
			fmt.Fprintf(w, "  only in bash: %s\n", strings.Join(r.Drift.OnlyInBash, ", "))
		}
	}
	if len(r.Warnings) > 0 {
		fmt.Fprintln(w, "\nWarnings:")
		for _, wMsg := range r.Warnings {
			fmt.Fprintln(w, "  !", wMsg)
		}
	}
}
