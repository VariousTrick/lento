package ui

import "github.com/charmbracelet/lipgloss"

var (
	colorGreen    = lipgloss.Color("#1DB954")
	colorText     = lipgloss.Color("#CDD6F4")
	colorSubtext  = lipgloss.Color("#A6ADC8")
	colorMuted    = lipgloss.Color("#6C7086")
	colorBorder   = lipgloss.Color("#313244")
	colorFocusBdr = lipgloss.Color("#1DB954")
	colorRowHl    = lipgloss.Color("#262738")
	colorPlayBg   = lipgloss.Color("#172A1F")
	colorPlaySel  = lipgloss.Color("#1F3728")
	colorHeart    = lipgloss.Color("#F38BA8")
)

type themeStyles struct {
	header             lipgloss.Style
	tabActive          lipgloss.Style
	tabNormal          lipgloss.Style
	panel              lipgloss.Style
	panelFocus         lipgloss.Style
	title              lipgloss.Style
	subtitle           lipgloss.Style
	muted              lipgloss.Style
	playingText        lipgloss.Style
	playingRow         lipgloss.Style
	selectedRow        lipgloss.Style
	selectedPlayingRow lipgloss.Style
	likedHeart         lipgloss.Style
	card               lipgloss.Style
	cardFocus          lipgloss.Style
	footer             lipgloss.Style
}

func newThemeStyles() themeStyles {
	// 顶栏、底栏与面板均保持透明背景，完全融入用户的终端背景色/毛玻璃效果。
	return themeStyles{
		header: lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(colorBorder).
			Foreground(colorText).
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
		playingRow: lipgloss.NewStyle().
			Background(colorPlayBg).
			Foreground(colorGreen).
			Bold(true),
		selectedRow: lipgloss.NewStyle().
			Background(colorRowHl).
			Foreground(colorText).
			Bold(true),
		selectedPlayingRow: lipgloss.NewStyle().
			Background(colorPlaySel).
			Foreground(colorGreen).
			Bold(true),
		likedHeart: lipgloss.NewStyle().
			Foreground(colorHeart).
			Bold(true),
		// 主页卡片：未选中项使用 HiddenBorder 与选中项 RoundedBorder 保持完全相同的盒模型宽度，彻底消除列偏移。
		card: lipgloss.NewStyle().
			Border(lipgloss.HiddenBorder()).
			Padding(0, 1),
		cardFocus: lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(colorGreen).
			Padding(0, 1),
		footer: lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(colorBorder).
			Foreground(colorText).
			Padding(0, 1),
	}
}
