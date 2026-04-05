package tui

import "github.com/charmbracelet/lipgloss"

// All Lipgloss styles are defined here and nowhere else.
// Use ANSI 256-colour codes for consistent rendering across terminals.

// Color palette — change here, propagates everywhere.
const (
	colorPrimary     = lipgloss.Color("183") // #d7afff lavender pastel
	colorPrimaryDark = lipgloss.Color("141") // #af87ff medium lavender
	colorAccent      = lipgloss.Color("189") // #d7d7ff light lavender
	colorTextWhite   = lipgloss.Color("255") // #eeeeee
	colorTextNormal  = lipgloss.Color("252") // #d0d0d0
	colorTextMuted   = lipgloss.Color("246") // #949494
	colorInfo        = lipgloss.Color("105") // #8787ff violet-blue
	colorSuccess     = lipgloss.Color("78")  // #5fd787 green
	colorWarning     = lipgloss.Color("222") // #ffd787 warm pastel yellow
	colorError       = lipgloss.Color("196") // #ff0000 red
)

var (
	// titleStyle is the app title bar at the top of every screen.
	titleStyle = lipgloss.NewStyle().
			Bold(true).
			Foreground(colorPrimary).
			PaddingBottom(1)

	// subtitleStyle is used for secondary headings and section labels.
	subtitleStyle = lipgloss.NewStyle().
			Bold(true).
			Foreground(colorTextNormal)

	// cursorStyle renders the > cursor indicator for list items.
	cursorStyle = lipgloss.NewStyle().
			Foreground(colorPrimary).
			Bold(true)

	// normalItemStyle renders a non-selected list item.
	normalItemStyle = lipgloss.NewStyle().
			Foreground(colorTextNormal)

	// selectedItemStyle renders the currently selected list item.
	selectedItemStyle = lipgloss.NewStyle().
				Foreground(colorTextWhite).
				Bold(true)

	// mutedStyle is used for secondary, low-priority text.
	mutedStyle = lipgloss.NewStyle().
			Foreground(colorTextMuted)

	// errorStyle renders error messages.
	errorStyle = lipgloss.NewStyle().
			Foreground(colorError).
			Bold(true)

	// warningStyle renders non-fatal, actionable warnings.
	warningStyle = lipgloss.NewStyle().
			Foreground(colorWarning).
			Bold(true)

	// infoStyle renders informational messages and success notices.
	infoStyle = lipgloss.NewStyle().
			Foreground(colorInfo)

	// detectedCLIStyle renders discovered local providers in setup.
	detectedCLIStyle = lipgloss.NewStyle().
				Foreground(colorInfo)

	// keyHintStyle renders the key binding hints at the bottom of screens.
	keyHintStyle = lipgloss.NewStyle().
			Foreground(colorTextMuted)

	// keyStyle renders the key portion of a hint (e.g. "[c]").
	keyStyle = lipgloss.NewStyle().
			Foreground(colorTextMuted).
			Bold(true)

	// statLabelStyle renders vault stat labels (e.g. "Wiki:").
	statLabelStyle = lipgloss.NewStyle().
			Foreground(colorTextMuted)

	// statValueStyle renders vault stat values (e.g. "87 notes").
	statValueStyle = lipgloss.NewStyle().
			Foreground(colorTextNormal).
			Bold(true)

	// spinnerStyle renders the spinner frame during loading.
	spinnerStyle = lipgloss.NewStyle().
			Foreground(colorPrimary)

	// effortBadgeStyle renders the selected effort level inline with a model.
	effortBadgeStyle = lipgloss.NewStyle().
				Foreground(colorAccent).
				Bold(true)
)

// spinnerFrames is the default spinner animation sequence.
var spinnerFrames = []string{"⠋", "⠙", "⠹", "⠸", "⠼", "⠴", "⠦", "⠧", "⠇", "⠏"}
