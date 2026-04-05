package tui

import "github.com/charmbracelet/lipgloss"

// All Lipgloss styles are defined here and nowhere else.
// Use ANSI 256-colour codes for consistent rendering across terminals.

var (
	// titleStyle is the app title bar at the top of every screen.
	titleStyle = lipgloss.NewStyle().
			Bold(true).
			Foreground(lipgloss.Color("39")). // bright cyan
			PaddingBottom(1)

	// subtitleStyle is used for secondary headings and section labels.
	subtitleStyle = lipgloss.NewStyle().
			Bold(true).
			Foreground(lipgloss.Color("252")) // light grey

	// cursorStyle renders the > cursor indicator for list items.
	cursorStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color("39")). // bright cyan
			Bold(true)

	// normalItemStyle renders a non-selected list item.
	normalItemStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color("252")) // light grey

	// selectedItemStyle renders the currently selected list item.
	selectedItemStyle = lipgloss.NewStyle().
				Foreground(lipgloss.Color("255")). // white
				Bold(true)

	// mutedStyle is used for secondary, low-priority text.
	mutedStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color("242")) // readable grey

	// errorStyle renders error messages.
	errorStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color("196")). // bright red
			Bold(true)

	// warningStyle renders non-fatal, actionable warnings.
	warningStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color("214")). // amber
			Bold(true)

	// infoStyle renders informational messages and success notices.
	infoStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color("111")) // pastel slate/blue

	// detectedCLIStyle renders discovered local providers in setup.
	detectedCLIStyle = lipgloss.NewStyle().
				Foreground(lipgloss.Color("111")) // pastel slate/blue

	// keyHintStyle renders the key binding hints at the bottom of screens.
	keyHintStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color("244")) // medium grey

	// keyStyle renders the key portion of a hint (e.g. "[c]").
	keyStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color("244")). // medium grey
			Bold(true)

	// statLabelStyle renders vault stat labels (e.g. "Wiki:").
	statLabelStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color("244"))

	// statValueStyle renders vault stat values (e.g. "87 notes").
	statValueStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color("252")).
			Bold(true)

	// spinnerStyle renders the spinner frame during loading.
	spinnerStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color("39"))

	// effortBadgeStyle renders the selected effort level inline with a model.
	effortBadgeStyle = lipgloss.NewStyle().
				Foreground(lipgloss.Color("39")). // bright cyan
				Bold(true)
)

// spinnerFrames is the default spinner animation sequence.
var spinnerFrames = []string{"⠋", "⠙", "⠹", "⠸", "⠼", "⠴", "⠦", "⠧", "⠇", "⠏"}
