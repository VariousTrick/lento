package ui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"

	"lento/internal/lyrics"
)

func (m Model) renderLyricsPage(w, h int) string {
	innerW := maxInt(20, w-4)
	innerH := maxInt(8, h-2)

	// 宽屏下左侧保留大封面 + 曲目信息，右侧大字居中滚动歌词；窄屏直接全宽显示歌词。
	showCoverCol := innerW >= 72 && m.nowName != ""
	leftW := 0
	if showCoverCol {
		leftW = 30
	}
	rightW := maxInt(20, innerW-leftW-2)

	var rightLines []string
	switch {
	case m.nowName == "":
		rightLines = append(rightLines, m.styles.muted.Render(m.msg.EmptyPlaying))
	case m.lyricsLoading:
		rightLines = append(rightLines, m.styles.muted.Render(m.msg.LyricsLoading))
	case len(m.lyricsLines) == 0:
		rightLines = append(rightLines, m.styles.muted.Render(m.msg.LyricsEmpty))
	default:
		active := lyrics.ActiveIndex(m.lyricsLines, m.posMs)
		if active < 0 {
			active = 0
		}
		// 让当前高亮行尽量保持在垂直居中位置。
		start := active - innerH/2
		if start < 0 {
			start = 0
		}
		if start+innerH > len(m.lyricsLines) {
			start = maxInt(0, len(m.lyricsLines)-innerH)
		}

		for i := start; i < len(m.lyricsLines) && len(rightLines) < innerH; i++ {
			text := strings.TrimSpace(m.lyricsLines[i].Words)
			if text == "" {
				text = "♪"
			}
			lineStr := truncateWidth(text, rightW)
			if i == active {
				lineStr = m.styles.playingText.Render("▶ " + lineStr)
			} else if i == active-1 || i == active+1 {
				lineStr = m.styles.title.Render(lineStr)
			} else {
				lineStr = m.styles.muted.Render(lineStr)
			}
			rightLines = append(rightLines, lipgloss.PlaceHorizontal(rightW, lipgloss.Center, lineStr))
		}
	}

	// 垂直居中填充不足一屏的歌词。
	for len(rightLines) < innerH {
		rightLines = append(rightLines, "")
	}
	lyricsCol := strings.Join(rightLines, "\n")

	if !showCoverCol {
		return m.styles.panelFocus.Width(w - 2).Height(h - 2).Render(lyricsCol)
	}

	var leftLines []string
	if m.lyricsCoverArt != "" {
		leftLines = append(leftLines, m.lyricsCoverArt)
		leftLines = append(leftLines, "")
	}
	leftLines = append(leftLines, m.styles.title.Render(truncateWidth(m.nowName, leftW)))
	leftLines = append(leftLines, m.styles.subtitle.Render(truncateWidth(m.nowArtist, leftW)))
	if m.nowAlbum != "" {
		leftLines = append(leftLines, m.styles.muted.Render(truncateWidth(m.nowAlbum, leftW)))
	}
	if m.lyricsSource != "" {
		leftLines = append(leftLines, "")
		leftLines = append(leftLines, m.styles.muted.Render(fmt.Sprintf("Source: %s", m.lyricsSource)))
	}

	leftBlock := lipgloss.NewStyle().Width(leftW).Render(strings.Join(leftLines, "\n"))
	body := lipgloss.JoinHorizontal(lipgloss.Top, leftBlock, "  ", lyricsCol)
	return m.styles.panelFocus.Width(w - 2).Height(h - 2).Render(body)
}
