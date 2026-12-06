package tui

import (
	"regexp"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/charmbracelet/lipgloss"
	"github.com/ggthedev/ospaman/internal/audit"
	"github.com/ggthedev/ospaman/internal/platform"
	"github.com/muesli/termenv"
)

var ansiCodes = regexp.MustCompile(`\x1b\[[0-9;]*m`)

// The status badge is colored. The invisible escape codes around it must not count toward the padding,
// or the DIRECTORY and ORIGIN columns drift by a different amount on every row. Plain-text tests never
// saw this because without a terminal there are no colors.
func TestPathTabColumnsAlignWhenColored(t *testing.T) {
	previous := lipgloss.ColorProfile()
	lipgloss.SetColorProfile(termenv.ANSI256)
	t.Cleanup(func() { lipgloss.SetColorProfile(previous) })

	origin := func(file string, line int) []audit.Origin {
		return []audit.Origin{{File: file, Line: line, Kind: audit.OriginStaticAssign}}
	}
	report := audit.AuditReport{
		OS: "linux", ActiveShell: "zsh", TraceStatus: audit.TraceSkipped,
		Entries: []audit.PathEntry{
			{Index: 1, RawDir: "/opt/venv/bin", ExpandedDir: "/opt/venv/bin", Status: audit.StatusRuntimeOnly},
			{Index: 2, RawDir: "/opt/tools/bin", ExpandedDir: "/opt/tools/bin", Status: audit.StatusOK, Origins: origin("/home/u/.zshrc", 3)},
			{Index: 3, RawDir: "/opt/dup/bin", ExpandedDir: "/opt/dup/bin", Status: audit.StatusDuplicate, IsDuplicate: true, Origins: origin("/home/u/.zprofile", 1)},
			{Index: 4, RawDir: "/opt/gone/bin", ExpandedDir: "/opt/gone/bin", Status: audit.StatusMissing, Origins: origin("/home/u/.zshenv", 3)},
		},
	}
	m := NewModel(platform.Environment{OS: "linux", HomeDir: "/home/u", ActiveShell: "zsh", EUid: 1000}, report)

	// Each row: row number, status, directory, origin. Record where the directory and origin start,
	// counted in visible characters.
	row := regexp.MustCompile(`^\W*\s*(\d+)\s+(\S+)\s+(/\S+)\s+(\S+)`)
	header := regexp.MustCompile(`^\W*\s*#\s+STATUS\s+DIRECTORY\s+ORIGIN`)
	var dirCols, originCols []int
	headerDir, headerOrigin := -1, -1
	for _, line := range regexp.MustCompile(`\n`).Split(ansiCodes.ReplaceAllString(m.viewPathTab(), ""), -1) {
		if header.MatchString(line) {
			headerDir = utf8.RuneCountInString(line[:strings.Index(line, "DIRECTORY")])
			headerOrigin = utf8.RuneCountInString(line[:strings.Index(line, "ORIGIN")])
			continue
		}
		loc := row.FindStringSubmatchIndex(line)
		if loc == nil {
			continue
		}
		dirCols = append(dirCols, utf8.RuneCountInString(line[:loc[6]]))
		originCols = append(originCols, utf8.RuneCountInString(line[:loc[8]]))
	}
	if len(dirCols) != 4 || headerDir < 0 {
		t.Fatalf("found %d table rows and header column %d, want 4 rows and a header", len(dirCols), headerDir)
	}
	// The column titles must sit above their columns.
	if headerDir != dirCols[0] || headerOrigin != originCols[0] {
		t.Errorf("header DIRECTORY/ORIGIN start at %d/%d but the rows start at %d/%d", headerDir, headerOrigin, dirCols[0], originCols[0])
	}
	for i := 1; i < len(dirCols); i++ {
		if dirCols[i] != dirCols[0] {
			t.Errorf("DIRECTORY column starts at %v on the four rows, want one position", dirCols)
			break
		}
	}
	for i := 1; i < len(originCols); i++ {
		if originCols[i] != originCols[0] {
			t.Errorf("ORIGIN column starts at %v on the four rows, want one position", originCols)
			break
		}
	}
}
