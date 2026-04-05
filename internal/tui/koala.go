package tui

import (
	"strings"

	"github.com/charmbracelet/lipgloss"
)

// Koala sprite — 23 cols × 16 pixel rows → 8 terminal rows.
// Ported from ~/projects/experiments/koala/main.go (empty rows trimmed).
//
// Legend: ' ' = transparent, '#' = black (#1a1a1a), '+' = violet (#745DB1)
var koalaArt = []string{
	"    ###         ###    ",
	"   #+++#       #+++#   ",
	"  #+++++#######+++++#  ",
	" #++++++#+++++#++++++# ",
	" #+++++#+++++++#+++++# ",
	" #++++#+++++++++#++++# ",
	" #+++#+++++++++++#+++# ",
	"  #++#+++++++++++#++#  ",
	"   ##++##++#++##++##   ",
	"    #++##+###+##++#    ",
	"    #+++++###+++++#    ",
	"    #+++++###+++++#    ",
	"     #+++++#+++++#     ",
	"     #+++++++++++#     ",
	"      ##+++++++##      ",
	"        #######        ",
}

const (
	koalaColorBlack  = lipgloss.Color("#1a1a1a")
	koalaColorViolet = lipgloss.Color("#745DB1")
)

var (
	kBlack  = lipgloss.NewStyle().Foreground(koalaColorBlack)
	kViolet = lipgloss.NewStyle().Foreground(koalaColorViolet)
	kBonV   = lipgloss.NewStyle().Foreground(koalaColorBlack).Background(koalaColorViolet)
	kVonB   = lipgloss.NewStyle().Foreground(koalaColorViolet).Background(koalaColorBlack)
)

func koalaChar(r int, c int) byte {
	if r >= len(koalaArt) {
		return ' '
	}
	row := koalaArt[r]
	if c >= len(row) {
		return ' '
	}
	return row[c]
}

func renderKoalaCell(top, bot byte) string {
	topT := top == ' '
	botT := bot == ' '

	switch {
	case topT && botT:
		return " "
	case topT:
		if bot == '#' {
			return kBlack.Render("▄")
		}
		return kViolet.Render("▄")
	case botT:
		if top == '#' {
			return kBlack.Render("▀")
		}
		return kViolet.Render("▀")
	case top == bot:
		if top == '#' {
			return kBlack.Render("█")
		}
		return kViolet.Render("█")
	case top == '#': // top=black, bot=violet → ▀ fg=black bg=violet
		return kBonV.Render("▀")
	default: // top=violet, bot=black → ▀ fg=violet bg=black
		return kVonB.Render("▀")
	}
}

// renderKoala returns the koala sprite as a styled string using half-block (▄/▀/█) rendering.
// Each pair of pixel rows collapses into one terminal row — output is 12 lines × 23 cols.
func renderKoala() string {
	rows := len(koalaArt)
	cols := len(koalaArt[0])
	var sb strings.Builder

	for r := 0; r < rows; r += 2 {
		if r > 0 {
			sb.WriteByte('\n')
		}
		for c := 0; c < cols; c++ {
			sb.WriteString(renderKoalaCell(koalaChar(r, c), koalaChar(r+1, c)))
		}
	}
	return sb.String()
}

// renderHeader renders the app header: koala sprite on the left, title + optional extra content on the right.
func renderHeader(title, extra string) string {
	sprite := lipgloss.NewStyle().MarginRight(2).Render(renderKoala())

	parts := []string{titleStyle.Render(title)}
	if extra != "" {
		parts = append(parts, extra)
	}
	text := lipgloss.JoinVertical(lipgloss.Left, parts...)

	return lipgloss.JoinHorizontal(lipgloss.Top, sprite, text)
}
