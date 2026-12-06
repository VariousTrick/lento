package ui

import (
	"strings"

	"github.com/charmbracelet/lipgloss"

	"lento/internal/spotify"
)

// renderHomeView 渲染无封面纯文字主页：上方双列对齐分组清单 + 底部完整简介详情卡。
func (m Model) renderHomeView(innerW, innerH int) string {
	if len(m.homeSections) == 0 {
		return m.styles.muted.Render(m.msg.Loading)
	}

	showDescCol := innerW >= 56
	titleW := innerW
	descW := 0
	if showDescCol {
		titleW = clamp(innerW*34/100, 24, 38)
		descW = maxInt(16, innerW-titleW-2)
	}

	var listLines []string
	cursorLine := 0
	globalIdx := 0
	selectedSecTitle := ""
	var selectedCard spotify.HomeCard
	hasSelected := false

	for sIdx, sec := range m.homeSections {
		if len(sec.Cards) == 0 {
			continue
		}
		if sIdx > 0 {
			listLines = append(listLines, "")
		}
		if sec.Title != "" {
			listLines = append(listLines, m.styles.title.Render("▎ "+truncateWidth(sec.Title, innerW-2)))
		}
		for _, c := range sec.Cards {
			isFocused := m.focus == focusMain && globalIdx == m.homeCursor
			if isFocused || (!hasSelected && globalIdx == m.homeCursor) {
				selectedSecTitle = sec.Title
				selectedCard = c
				hasSelected = true
				cursorLine = len(listLines)
			}

			prefix := "  "
			if isFocused {
				prefix = "▶ "
			}
			leftText := padRight(prefix+c.Title, titleW)
			if showDescCol {
				rightText := padRight(c.Subtitle, descW)
				fullRow := leftText + "  " + rightText
				switch {
				case isFocused:
					listLines = append(listLines, m.styles.selectedRow.Render(fullRow))
				case globalIdx == m.homeCursor:
					listLines = append(listLines, m.styles.playingText.Render(leftText)+"  "+m.styles.muted.Render(rightText))
				default:
					listLines = append(listLines, m.styles.subtitle.Render(leftText)+"  "+m.styles.muted.Render(rightText))
				}
			} else {
				switch {
				case isFocused:
					listLines = append(listLines, m.styles.selectedRow.Render(leftText))
				case globalIdx == m.homeCursor:
					listLines = append(listLines, m.styles.playingText.Render(leftText))
				default:
					listLines = append(listLines, m.styles.subtitle.Render(leftText))
				}
			}
			globalIdx++
		}
	}

	var detail []string
	if hasSelected && innerH >= 14 {
		// 底部详情预览区：按可用宽度自动换行完整展示选中歌单的全称与多行简介（矮终端自动隐藏以保留列表空间）。
		detail = append(detail, m.styles.muted.Render(strings.Repeat("─", innerW)))

		headText := m.styles.title.Render(selectedCard.Title)
		if selectedSecTitle != "" {
			headText = m.styles.playingText.Render(selectedSecTitle) + m.styles.muted.Render(" · ") + headText
		}
		headWrapped := lipgloss.NewStyle().Width(innerW).Render(headText)
		detail = append(detail, strings.Split(headWrapped, "\n")...)

		subText := selectedCard.Subtitle
		if subText == "" {
			subText = selectedCard.URI
		}
		subWrapped := lipgloss.NewStyle().Width(innerW).Render(m.styles.subtitle.Render(subText))
		detail = append(detail, strings.Split(subWrapped, "\n")...)
		detail = append(detail, m.styles.muted.Render(truncateWidth(m.msg.HomePreviewHint, innerW)))
	}

	listH := maxInt(3, innerH-len(detail))
	viewStart := 0
	if len(listLines) > listH {
		viewStart = clamp(cursorLine-listH/2, 0, len(listLines)-listH)
	}
	var visible []string
	for i := viewStart; i < len(listLines) && len(visible) < listH; i++ {
		visible = append(visible, listLines[i])
	}
	for len(visible) < listH {
		visible = append(visible, "")
	}

	return strings.Join(append(visible, detail...), "\n")
}

// jumpHomeSection 在主页分组清单中按分组快速跳转到上一组或下一组首项。
func (m *Model) jumpHomeSection(delta int) {
	if len(m.homeSections) == 0 || len(m.homeCards) == 0 {
		return
	}
	var starts []int
	idx := 0
	curSec := 0
	for _, sec := range m.homeSections {
		if len(sec.Cards) == 0 {
			continue
		}
		starts = append(starts, idx)
		if m.homeCursor >= idx && m.homeCursor < idx+len(sec.Cards) {
			curSec = len(starts) - 1
		}
		idx += len(sec.Cards)
	}
	if len(starts) == 0 {
		return
	}
	target := clamp(curSec+delta, 0, len(starts)-1)
	m.homeCursor = starts[target]
}
