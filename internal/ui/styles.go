package ui

import "github.com/charmbracelet/lipgloss"

var (
	colorGreen    = lipgloss.Color("#1DB954")
	colorText     = lipgloss.Color("#CDD6F4")
	colorSubtext  = lipgloss.Color("#A6ADC8")
	colorMuted    = lipgloss.Color("#6C7086")
	colorBorder   = lipgloss.Color("#313244")
	colorFocusBdr = lipgloss.Color("#1DB954")
	colorPanelBg  = lipgloss.Color("#181825")
	colorRowHl    = lipgloss.Color("#262738")
)

type themeStyles struct {
	header      lipgloss.Style
	tabActive   lipgloss.Style
	tabNormal   lipgloss.Style
	panel       lipgloss.Style
	panelFocus  lipgloss.Style
	title       lipgloss.Style
	subtitle    lipgloss.Style
	muted       lipgloss.Style
	playingText lipgloss.Style
	selectedRow lipgloss.Style
	card        lipgloss.Style
	cardFocus   lipgloss.Style
	footer      lipgloss.Style
}

func newThemeStyles() themeStyles {
	return themeStyles{
		header: lipgloss.NewStyle().
			Foreground(colorText).
			Background(colorPanelBg).
			Padding(0, 1),
		tabActive: lipgloss.NewStyle().
			Foreground(lipgloss.Color("#11111B")).
			Background(colorGreen).
			Bold(true).
			Padding(0, 1),
		tabNormal: lipgloss.NewStyle().
			Foreground(colorSubtext).
			Padding(0, 1),
		panel: lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(colorBorder).
			Padding(0, 1),
		panelFocus: lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(colorFocusBdr).
			Padding(0, 1),
		title: lipgloss.NewStyle().
			Foreground(colorText).
			Bold(true),
		subtitle: lipgloss.NewStyle().
			Foreground(colorSubtext),
		muted: lipgloss.NewStyle().
			Foreground(colorMuted),
		playingText: lipgloss.NewStyle().
			Foreground(colorGreen).
			Bold(true),
		selectedRow: lipgloss.NewStyle().
			Background(colorRowHl).
			Foreground(colorText).
			Bold(true),
		card: lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(colorBorder).
			Padding(0, 1),
		cardFocus: lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(colorGreen).
			Padding(0, 1),
		footer: lipgloss.NewStyle().
			Foreground(colorText).
			Background(colorPanelBg).
			Padding(0, 1),
	}
}
