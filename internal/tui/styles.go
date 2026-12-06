// Package tui implements the interactive Charmbracelet Bubble Tea terminal UI
// for auditing, reordering, editing, and syncing $PATH across shell configs.
package tui

import "github.com/charmbracelet/lipgloss"

var (
	colorAccent  = lipgloss.Color("39")  // Cyan-blue
	colorGreen   = lipgloss.Color("42")  // OK
	colorYellow  = lipgloss.Color("214") // Warning / DUP / RUNTIME
	colorRed     = lipgloss.Color("196") // Missing / Root / Error
	colorMuted   = lipgloss.Color("242") // Subtle text
	colorBorder  = lipgloss.Color("238")
	colorSelect  = lipgloss.Color("236")
	colorMagenta = lipgloss.Color("170")

	styleHeader = lipgloss.NewStyle().
			Bold(true).
			Foreground(lipgloss.Color("230")).
			Background(lipgloss.Color("62")).
			Padding(0, 1)

	styleTabActive = lipgloss.NewStyle().
			Bold(true).
			Foreground(lipgloss.Color("230")).
			Background(colorAccent).
			Padding(0, 1)

	styleTabInactive = lipgloss.NewStyle().
				Foreground(colorMuted).
				Padding(0, 1)

	stylePanel = lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(colorBorder).
			Padding(0, 1)

	styleSelectedRow = lipgloss.NewStyle().
				Background(colorSelect).
				Bold(true)

	styleBadgeOK      = lipgloss.NewStyle().Foreground(colorGreen).Bold(true)
	styleBadgeWarn    = lipgloss.NewStyle().Foreground(colorYellow).Bold(true)
	styleBadgeErr     = lipgloss.NewStyle().Foreground(colorRed).Bold(true)
	styleBadgeRuntime = lipgloss.NewStyle().Foreground(colorMagenta).Bold(true)
	styleMuted        = lipgloss.NewStyle().Foreground(colorMuted)
	styleFooter       = lipgloss.NewStyle().Foreground(colorMuted).Padding(0, 1)

	styleModal = lipgloss.NewStyle().
			Border(lipgloss.DoubleBorder()).
			BorderForeground(colorAccent).
			Padding(1, 2)
)
