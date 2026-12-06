package ui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"

	"lento/internal/spotify"
)

func (m Model) View() string {
	if m.width <= 0 || m.height <= 0 {
		return m.msg.Loading
	}

	header := m.renderHeader()
	footer := m.renderFooter()
	bodyH := maxInt(6, m.height-lipgloss.Height(header)-lipgloss.Height(footer))
	body := m.renderBody(bodyH)

	return lipgloss.JoinVertical(lipgloss.Left, header, body, footer)
}

func (m Model) renderHeader() string {
	tab := func(num int, label string, active bool) string {
		txt := fmt.Sprintf("[%d] %s", num, label)
		if active {
			return m.styles.tabActive.Render(txt)
		}
		return m.styles.tabNormal.Render(txt)
	}

	homeTab := tab(1, m.msg.NavHome, m.view == viewHome)
	queueTab := tab(2, m.msg.NavQueue, m.view == viewQueue)
	setTab := tab(3, m.msg.NavSettings, m.view == viewSettings)

	searchBox := m.styles.muted.Render("🔍 " + m.msg.SearchPlaceholder)
	if m.searching {
		searchBox = m.searchInput.View()
	} else if m.view == viewSearch && m.searchInput.Value() != "" {
		searchBox = m.styles.title.Render("🔍 " + m.searchInput.Value())
	}

	left := lipgloss.JoinHorizontal(lipgloss.Center, homeTab, " ", queueTab, " ", setTab, "   ", searchBox)
	right := m.styles.playingText.Render("♪ lento")
	innerW := maxInt(20, m.width-4)
	gap := maxInt(1, innerW-lipgloss.Width(left)-lipgloss.Width(right))
	row := left + strings.Repeat(" ", gap) + right
	return m.styles.header.Width(m.width - 2).Render(row)
}

func (m Model) renderBody(bodyH int) string {
	showLeft := !m.hideLeft && m.width >= 85
	showRight := !m.hideRight && m.width >= 120

	leftW := 0
	if showLeft {
		leftW = 26
	}
	rightW := 0
	if showRight {
		rightW = 30
	}
	mainW := maxInt(20, m.width-leftW-rightW)

	if !showLeft && m.focus == focusLibrary {
		return m.renderLibraryPanel(m.width, bodyH)
	}

	parts := make([]string, 0, 3)
	if showLeft {
		parts = append(parts, m.renderLibraryPanel(leftW, bodyH))
	}
	parts = append(parts, m.renderMainPanel(mainW, bodyH))
	if showRight {
		parts = append(parts, m.renderNowPlayingPanel(rightW, bodyH))
	}
	return lipgloss.JoinHorizontal(lipgloss.Top, parts...)
}

func (m Model) renderLibraryPanel(w, h int) string {
	innerW := maxInt(10, w-4)
	innerH := maxInt(3, h-2)

	filterText := m.msg.FilterAll
	if m.libFilter == filterPlaylist {
		filterText = m.msg.FilterPlaylist
	} else if m.libFilter == filterAlbum {
		filterText = m.msg.FilterAlbum
	}

	var lines []string
	lines = append(lines, m.styles.title.Render(truncateWidth(m.msg.LibraryTitle, innerW)))
	lines = append(lines, m.styles.muted.Render(truncateWidth("[f] "+filterText, innerW)))
	lines = append(lines, m.styles.muted.Render(strings.Repeat("─", innerW)))

	items := m.filteredLibrary()
	maxRows := maxInt(1, innerH-len(lines))
	start := clamp(m.libTop, 0, maxInt(0, len(items)-maxRows))
	for i := start; i < len(items) && i < start+maxRows; i++ {
		it := items[i]
		prefix := "♫ "
		if it.Kind == spotify.KindLiked {
			prefix = "♥ "
		} else if it.Kind == spotify.KindAlbum {
			prefix = "◎ "
		}
		text := padRight(prefix+it.Name, innerW)
		if i == m.libCursor && m.focus == focusLibrary {
			lines = append(lines, m.styles.selectedRow.Render(text))
		} else if it.URI == m.contextURI {
			lines = append(lines, m.styles.playingText.Render(text))
		} else {
			lines = append(lines, m.styles.subtitle.Render(text))
		}
	}

	box := m.styles.panel
	if m.focus == focusLibrary {
		box = m.styles.panelFocus
	}
	return box.Width(w - 2).Height(h - 2).Render(strings.Join(lines, "\n"))
}

func (m Model) renderMainPanel(w, h int) string {
	innerW := maxInt(16, w-4)
	innerH := maxInt(4, h-2)

	var content string
	switch {
	case m.loading:
		content = m.styles.muted.Render(m.msg.Loading)
	case m.view == viewHome:
		content = m.renderHomeContent(innerW, innerH)
	case m.view == viewQueue:
		content = m.renderQueueContent(innerW, innerH)
	case m.view == viewSettings:
		content = m.renderSettingsContent(innerW)
	case m.view == viewSearch && len(m.tracks) == 0:
		content = m.styles.muted.Render(m.msg.SearchEmpty)
	default:
		content = m.renderTrackTable(innerW, innerH)
	}

	box := m.styles.panel
	if m.focus == focusMain {
		box = m.styles.panelFocus
	}
	return box.Width(w - 2).Height(h - 2).Render(content)
}

func (m Model) renderHomeContent(innerW, innerH int) string {
	if len(m.homeSections) == 0 {
		return m.styles.muted.Render(m.msg.Loading)
	}

	cols := 2
	if innerW >= 84 {
		cols = 3
	}
	cardW := maxInt(18, (innerW-(cols-1)*2)/cols)

	var allLines []string
	cursorLine := 0
	globalIdx := 0

	for sIdx, sec := range m.homeSections {
		if sIdx > 0 {
			allLines = append(allLines, "")
		}
		if sec.Title != "" {
			allLines = append(allLines, m.styles.title.Render("▎ "+truncateWidth(sec.Title, innerW-2)))
		}
		var rowCards []string
		rowHasCursor := false
		for _, c := range sec.Cards {
			title := truncateWidth(c.Title, cardW-3)
			sub := truncateWidth(c.Subtitle, cardW-3)
			if sub == "" {
				sub = " "
			}
			body := m.styles.title.Render(title) + "\n" + m.styles.muted.Render(sub)
			style := m.styles.card
			if globalIdx == m.homeCursor && m.focus == focusMain {
				style = m.styles.cardFocus
				rowHasCursor = true
			}
			rowCards = append(rowCards, style.Width(cardW).Render(body))
			globalIdx++
			if len(rowCards) == cols {
				if rowHasCursor {
					cursorLine = len(allLines)
				}
				joinedRow := lipgloss.JoinHorizontal(lipgloss.Top, rowCards...)
				allLines = append(allLines, strings.Split(joinedRow, "\n")...)
				rowCards = nil
				rowHasCursor = false
			}
		}
		if len(rowCards) > 0 {
			if rowHasCursor {
				cursorLine = len(allLines)
			}
			joinedRow := lipgloss.JoinHorizontal(lipgloss.Top, rowCards...)
			allLines = append(allLines, strings.Split(joinedRow, "\n")...)
		}
	}

	start := scrollOffset(cursorLine, innerH, len(allLines))
	end := minInt(len(allLines), start+innerH)
	return strings.Join(allLines[start:end], "\n")
}

func (m Model) renderQueueContent(innerW, innerH int) string {
	var lines []string
	lines = append(lines, m.styles.title.Render(truncateWidth(m.msg.NavQueue, innerW))+"  "+
		m.styles.muted.Render(fmt.Sprintf(m.msg.TracksCount, len(m.queue))))
	lines = append(lines, m.styles.muted.Render(strings.Repeat("─", innerW)))

	if len(m.queue) == 0 {
		lines = append(lines, m.styles.muted.Render(m.msg.QueueEmpty))
		return strings.Join(lines, "\n")
	}

	maxRows := maxInt(1, innerH-len(lines))
	start := clamp(m.queueTop, 0, maxInt(0, len(m.queue)-maxRows))
	for i := start; i < len(m.queue) && i < start+maxRows; i++ {
		q := m.queue[i]
		row := padRight(fmt.Sprintf("%2d", i+1), 4) +
			padRight(q.Name, (innerW-12)*55/100) + " " +
			padRight(q.Artist, (innerW-12)*35/100) + " " +
			padRight(formatMs(q.DurationMs), 6)
		if i == m.queueCursor && m.focus == focusMain {
			lines = append(lines, m.styles.selectedRow.Render(row))
		} else {
			lines = append(lines, m.styles.subtitle.Render(row))
		}
	}
	return strings.Join(lines, "\n")
}

func (m Model) renderTrackTable(innerW, innerH int) string {
	var lines []string
	headerTitle := m.listTitle
	if headerTitle == "" {
		headerTitle = m.msg.NavHome
	}
	countLabel := fmt.Sprintf(m.msg.TracksCount, len(m.tracks))
	if m.listTotal > len(m.tracks) {
		countLabel = fmt.Sprintf("%d / %d", len(m.tracks), m.listTotal)
	}
	lines = append(lines, m.styles.title.Render(truncateWidth(headerTitle, innerW-16))+"  "+
		m.styles.muted.Render(countLabel))

	showAlbum := innerW >= 64
	durW := 6
	idxW := 4
	remain := innerW - idxW - durW - 4
	titleW := remain * 45 / 100
	artistW := remain - titleW
	albumW := 0
	if showAlbum {
		titleW = remain * 38 / 100
		artistW = remain * 28 / 100
		albumW = remain - titleW - artistW - 2
	}

	colHead := padRight(m.msg.ColIndex, idxW) + " " +
		padRight(m.msg.ColTitle, titleW) + " " +
		padRight(m.msg.ColArtist, artistW)
	if showAlbum {
		colHead += " " + padRight(m.msg.ColAlbum, albumW)
	}
	colHead += " " + padRight(m.msg.ColDuration, durW)
	lines = append(lines, m.styles.muted.Render(colHead))
	lines = append(lines, m.styles.muted.Render(strings.Repeat("─", innerW)))

	maxRows := maxInt(1, innerH-len(lines))
	start := clamp(m.trackTop, 0, maxInt(0, len(m.tracks)-maxRows))
	for i := start; i < len(m.tracks) && i < start+maxRows; i++ {
		tr := m.tracks[i]
		idxText := fmt.Sprintf("%2d", i+1)
		if tr.URI == m.nowURI {
			idxText = "▶ "
		}
		row := padRight(idxText, idxW) + " " +
			padRight(tr.Name, titleW) + " " +
			padRight(tr.Artist, artistW)
		if showAlbum {
			row += " " + padRight(tr.Album, albumW)
		}
		row += " " + padRight(formatMs(tr.DurationMs), durW)

		if i == m.trackCursor && m.focus == focusMain {
			lines = append(lines, m.styles.selectedRow.Render(row))
		} else if tr.URI == m.nowURI {
			lines = append(lines, m.styles.playingText.Render(row))
		} else {
			lines = append(lines, m.styles.subtitle.Render(row))
		}
	}
	if m.loadingMore {
		lines = append(lines, m.styles.muted.Render(m.msg.LoadingMore))
	}
	return strings.Join(lines, "\n")
}

func (m Model) renderNowPlayingPanel(w, h int) string {
	innerW := maxInt(14, w-4)
	innerH := maxInt(6, h-2)
	var lines []string
	lines = append(lines, m.styles.title.Render(truncateWidth(m.msg.NowPlaying, innerW)))
	lines = append(lines, "")

	if m.nowName == "" {
		lines = append(lines, m.styles.muted.Render(truncateWidth(m.msg.EmptyPlaying, innerW)))
	} else {
		if m.nowCoverArt != "" {
			lines = append(lines, m.nowCoverArt)
			lines = append(lines, "")
		}
		lines = append(lines, m.styles.title.Render(truncateWidth(m.nowName, innerW)))
		lines = append(lines, m.styles.subtitle.Render(truncateWidth(m.nowArtist, innerW)))
		if m.nowAlbum != "" {
			lines = append(lines, m.styles.muted.Render(truncateWidth(m.nowAlbum, innerW)))
		}
		if m.nowAudio != "" {
			lines = append(lines, m.styles.playingText.Render(truncateWidth(m.nowAudio, innerW)))
		}
	}

	// 右栏下半部分填充“接下来播放”前 5 首预览，避免右栏大面积空旷。
	if len(m.queue) > 0 && len(lines)+4 < innerH {
		lines = append(lines, "")
		lines = append(lines, m.styles.muted.Render(strings.Repeat("─", innerW)))
		lines = append(lines, m.styles.title.Render(truncateWidth(m.msg.NextUp, innerW)))
		remain := innerH - len(lines)
		for i := 0; i < len(m.queue) && i < remain && i < 6; i++ {
			q := m.queue[i]
			itemText := fmt.Sprintf("%d. %s - %s", i+1, q.Name, q.Artist)
			lines = append(lines, m.styles.subtitle.Render(truncateWidth(itemText, innerW)))
		}
	}

	return m.styles.panel.Width(w - 2).Height(h - 2).Render(strings.Join(lines, "\n"))
}

func (m Model) renderFooter() string {
	innerW := maxInt(20, m.width-4)
	icon := "❚❚"
	if m.playing {
		icon = "▶"
	}

	leftText := m.msg.EmptyPlaying
	if m.backendStarting {
		leftText = m.msg.EngineStarting
	} else if m.nowName != "" {
		leftText = fmt.Sprintf("%s %s - %s", icon, m.nowName, m.nowArtist)
	}

	var statusParts []string
	if m.shuffle {
		statusParts = append(statusParts, m.styles.playingText.Render("["+m.msg.ShuffleLabel+"]"))
	}
	if m.repeat {
		statusParts = append(statusParts, m.styles.playingText.Render("["+m.msg.RepeatLabel+"]"))
	}
	volStr := fmt.Sprintf("Vol %d%%", m.volume)
	if m.statusErr != "" {
		volStr = truncateWidth("Err: "+m.statusErr, 26)
	}
	statusParts = append(statusParts, m.styles.subtitle.Render(volStr))
	rightText := strings.Join(statusParts, " ")

	leftMax := maxInt(10, innerW-lipgloss.Width(rightText)-2)
	leftCol := truncateWidth(leftText, leftMax)
	gap := maxInt(1, innerW-lipgloss.Width(leftCol)-lipgloss.Width(rightText))
	line1 := m.styles.title.Render(leftCol) + strings.Repeat(" ", gap) + rightText

	barW := maxInt(16, innerW-18)
	fill := 0
	if m.durationMs > 0 {
		fill = int(m.posMs * int64(barW) / m.durationMs)
	}
	fill = clamp(fill, 0, barW)
	progress := fmt.Sprintf("%s  %s●%s  %s",
		formatMs(m.posMs),
		strings.Repeat("━", fill),
		strings.Repeat("─", maxInt(0, barW-fill)),
		formatMs(m.durationMs),
	)
	line2 := m.styles.playingText.Render(lipgloss.PlaceHorizontal(innerW, lipgloss.Center, progress))

	return m.styles.footer.Width(m.width - 2).Render(line1 + "\n" + line2)
}

func scrollOffset(cursor, maxRows, total int) int {
	if total <= maxRows || cursor < maxRows {
		return 0
	}
	return minInt(cursor-maxRows+1, total-maxRows)
}
