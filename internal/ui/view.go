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
	if m.showHelp {
		return m.renderHelpModal()
	}
	if len(m.artistPicker) > 0 {
		return m.renderArtistPickerModal()
	}
	if m.view == viewLyrics {
		return m.renderLyricsPage(m.width, m.height)
	}

	var header string
	var headerH int
	if m.renderCache != nil && m.renderCache.headerVer == m.uiVer && m.renderCache.headerStr != "" {
		header = m.renderCache.headerStr
		headerH = m.renderCache.headerH
	} else {
		header = m.renderHeader()
		headerH = lipgloss.Height(header)
		if m.renderCache != nil {
			m.renderCache.headerVer = m.uiVer
			m.renderCache.headerStr = header
			m.renderCache.headerH = headerH
		}
	}

	footer := m.renderFooter()
	bodyH := maxInt(6, m.height-headerH-lipgloss.Height(footer))

	var body string
	if m.renderCache != nil && m.renderCache.bodyVer == m.uiVer && m.renderCache.bodyH == bodyH && m.renderCache.bodyStr != "" {
		body = m.renderCache.bodyStr
	} else {
		body = m.renderBody(bodyH)
		if m.renderCache != nil {
			m.renderCache.bodyVer = m.uiVer
			m.renderCache.bodyH = bodyH
			m.renderCache.bodyStr = body
		}
	}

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
	lyricsTab := tab(3, m.msg.NavLyrics, m.view == viewLyrics)
	setTab := tab(4, m.msg.NavSettings, m.view == viewSettings)

	searchBox := m.styles.muted.Render("🔍 " + m.msg.SearchPlaceholder)
	if m.searching {
		searchBox = m.searchInput.View()
	} else if m.view == viewSearch && m.searchInput.Value() != "" {
		searchBox = m.styles.title.Render("🔍 " + m.searchInput.Value())
	}

	left := lipgloss.JoinHorizontal(lipgloss.Center, homeTab, " ", queueTab, " ", lyricsTab, " ", setTab, "   ", searchBox)
	right := m.styles.playingText.Render("♪ lento")
	innerW := maxInt(20, m.width-4)
	gap := maxInt(1, innerW-lipgloss.Width(left)-lipgloss.Width(right))
	row := left + strings.Repeat(" ", gap) + right
	if m.height < 26 {
		return lipgloss.NewStyle().Foreground(colorText).Padding(0, 1).Width(m.width).Render(row)
	}
	return m.styles.header.Width(m.width - 2).Render(row)
}

func (m Model) renderBody(bodyH int) string {
	if m.view == viewLyrics {
		return m.renderLyricsPage(m.width, bodyH)
	}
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
	if m.focus == focusLibrary && (m.filtering || m.filterInput.Value() != "") {
		lines = append(lines, "/ "+m.filterInput.View())
	} else {
		lines = append(lines, m.styles.muted.Render(truncateWidth("[f] "+filterText, innerW)))
	}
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
		isPlayingCtx := it.URI == m.contextURI ||
			(it.Kind == spotify.KindLiked && strings.HasSuffix(m.contextURI, ":collection"))
		if i == m.libCursor && m.focus == focusLibrary {
			lines = append(lines, m.styles.selectedRow.Render(text))
		} else if isPlayingCtx {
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
		content = m.renderHomeView(innerW, innerH)
	case m.view == viewArtist:
		content = m.renderArtistContent(innerW, innerH)
	case m.view == viewQueue:
		content = m.renderQueueContent(innerW, innerH)
	case m.view == viewSettings:
		content = m.renderSettingsContent(innerW, innerH)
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

func (m Model) renderArtistContent(innerW, innerH int) string {
	if m.artistDetail == nil {
		return m.styles.muted.Render(m.msg.Loading)
	}
	var lines []string
	lines = append(lines, m.styles.title.Render("♪ "+truncateWidth(m.artistDetail.Name, innerW-2)))
	lines = append(lines, m.styles.muted.Render(strings.Repeat("─", innerW)))

	lines = append(lines, m.styles.title.Render(m.msg.ArtistTopTracks))
	topLen := len(m.artistDetail.TopTracks)
	for i, tr := range m.artistDetail.TopTracks {
		row := padRight(fmt.Sprintf("%2d", i+1), 4) +
			padRight(tr.Name, (innerW-12)*60/100) + " " +
			padRight(tr.Album, (innerW-12)*35/100) + " " +
			padRight(formatMs(tr.DurationMs), 6)
		if i == m.artistCursor && m.focus == focusMain {
			lines = append(lines, m.styles.selectedRow.Render(row))
		} else if tr.URI == m.nowURI {
			lines = append(lines, m.styles.playingText.Render(row))
		} else {
			lines = append(lines, m.styles.subtitle.Render(row))
		}
	}

	if len(m.artistDetail.Albums) > 0 {
		lines = append(lines, "")
		lines = append(lines, m.styles.title.Render(m.msg.ArtistAlbums))
		for i, alb := range m.artistDetail.Albums {
			idx := topLen + i
			row := padRight("◎ "+alb.Name, innerW-8) + " " + padRight(alb.Subtitle, 6)
			if idx == m.artistCursor && m.focus == focusMain {
				lines = append(lines, m.styles.selectedRow.Render(row))
			} else {
				lines = append(lines, m.styles.subtitle.Render(row))
			}
		}
	}

	start := clamp(m.artistTop, 0, maxInt(0, len(lines)-innerH))
	end := minInt(len(lines), start+innerH)
	return strings.Join(lines[start:end], "\n")
}

func (m Model) renderQueueContent(innerW, innerH int) string {
	queue := m.filteredQueue()
	var lines []string
	lines = append(lines, m.styles.title.Render(truncateWidth(m.msg.NavQueue, innerW))+"  "+
		m.styles.muted.Render(fmt.Sprintf(m.msg.TracksCount, len(queue))))
	if m.focus == focusMain && (m.filtering || m.filterInput.Value() != "") {
		lines = append(lines, "/ "+m.filterInput.View())
	}
	lines = append(lines, m.styles.muted.Render(strings.Repeat("─", innerW)))

	if len(queue) == 0 {
		lines = append(lines, m.styles.muted.Render(m.msg.QueueEmpty))
		return strings.Join(lines, "\n")
	}

	maxRows := maxInt(1, innerH-len(lines))
	start := clamp(m.queueTop, 0, maxInt(0, len(queue)-maxRows))
	for i := start; i < len(queue) && i < start+maxRows; i++ {
		q := queue[i]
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
	tracks := m.filteredTracks()
	var lines []string
	headerTitle := m.listTitle
	if headerTitle == "" {
		headerTitle = m.msg.NavHome
	}
	countLabel := fmt.Sprintf(m.msg.TracksCount, len(tracks))
	if m.listTotal > len(m.tracks) && m.filterInput.Value() == "" {
		countLabel = fmt.Sprintf("%d / %d", len(m.tracks), m.listTotal)
	}
	lines = append(lines, m.styles.title.Render(truncateWidth(headerTitle, innerW-16))+"  "+
		m.styles.muted.Render(countLabel))
	if m.focus == focusMain && (m.filtering || m.filterInput.Value() != "") {
		lines = append(lines, "/ "+m.filterInput.View())
	}

	showAlbum := innerW >= 64
	showLiked := m.cfg.ShowTrackLiked && m.listKind != spotify.KindLiked
	durW := 6
	idxW := 4
	likeW := 0
	extraGap := 4
	if showLiked {
		likeW = 2
		extraGap += likeW + 1
	}
	remain := innerW - idxW - durW - extraGap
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
	if showLiked {
		colHead += " " + padRight("♥", likeW)
	}
	colHead += " " + padRight(m.msg.ColDuration, durW)
	lines = append(lines, m.styles.muted.Render(colHead))
	lines = append(lines, m.styles.muted.Render(strings.Repeat("─", innerW)))

	maxRows := maxInt(1, innerH-len(lines))
	start := clamp(m.trackTop, 0, maxInt(0, len(tracks)-maxRows))
	for i := start; i < len(tracks) && i < start+maxRows; i++ {
		isCursor := i == m.trackCursor && m.focus == focusMain
		lines = append(lines, m.renderTrackTableRow(tracks[i], i, isCursor, showAlbum, showLiked, idxW, titleW, artistW, albumW, durW))
	}
	if m.loadingMore {
		lines = append(lines, m.styles.muted.Render(m.msg.LoadingMore))
	}
	return strings.Join(lines, "\n")
}

func (m Model) renderTrackTableRow(tr spotify.Track, idx int, isCursor, showAlbum, showLiked bool, idxW, titleW, artistW, albumW, durW int) string {
	isPlaying := tr.URI == m.nowURI && m.nowURI != ""
	idxText := fmt.Sprintf("%2d", idx+1)
	if isPlaying {
		idxText = "▶ "
	}

	prefix := padRight(idxText, idxW) + " " +
		padRight(tr.Name, titleW) + " " +
		padRight(tr.Artist, artistW)
	if showAlbum {
		prefix += " " + padRight(tr.Album, albumW)
	}
	durText := " " + padRight(formatMs(tr.DurationMs), durW)

	rowStyle := m.styles.subtitle
	switch {
	case isCursor && isPlaying:
		rowStyle = m.styles.selectedPlayingRow
	case isCursor:
		rowStyle = m.styles.selectedRow
	case isPlaying:
		rowStyle = m.styles.playingRow
	}

	if !showLiked {
		return rowStyle.Render(prefix + durText)
	}

	heartText := "  "
	isLiked := m.isTrackLiked(tr.URI, tr.Name, tr.Artist)
	if isLiked {
		heartText = "♥ "
	}
	if !isLiked {
		return rowStyle.Render(prefix + " " + heartText + durText)
	}

	// 已收藏时保持整行背景底色连续，仅把 ♥ 图标染成亮粉红色以保证清晰辨识。
	heartStyle := m.styles.likedHeart
	if isCursor || isPlaying {
		heartStyle = rowStyle.Foreground(colorHeart)
	}
	return rowStyle.Render(prefix+" ") + heartStyle.Render(heartText) + rowStyle.Render(durText)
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
		if m.nowCoverArt != "" && h >= 22 {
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

	// 右栏下半部分尽量铺满“接下来播放”待播队列，充分利用垂直空间。
	if len(m.queue) > 0 && len(lines)+4 < innerH {
		lines = append(lines, "")
		lines = append(lines, m.styles.muted.Render(strings.Repeat("─", innerW)))
		lines = append(lines, m.styles.title.Render(truncateWidth(m.msg.NextUp, innerW)))
		remain := innerH - len(lines)
		for i := 0; i < len(m.queue) && i < remain; i++ {
			q := m.queue[i]
			itemText := fmt.Sprintf("%2d. %s - %s", i+1, q.Name, q.Artist)
			lines = append(lines, m.styles.subtitle.Render(truncateWidth(itemText, innerW)))
		}
	}

	return m.styles.panel.Width(w - 2).Height(h - 2).Render(strings.Join(lines, "\n"))
}

func (m Model) renderFooter() string {
	compact := m.height < 26
	innerW := maxInt(20, m.width-4)
	showMini := !compact && m.coverProto != ProtoNone && m.width >= 60 && m.height >= 10

	rightW := innerW
	if showMini {
		rightW = maxInt(16, innerW-10)
	}

	icon := "❚❚"
	if m.playing {
		icon = "▶"
	}

	shufText := m.msg.ShuffleLabel + ":" + m.msg.StateOff
	shufStyle := m.styles.muted
	if m.shuffle {
		shufText = m.msg.ShuffleLabel + ":" + m.msg.StateOn
		shufStyle = m.styles.playingText
	}

	repText := m.msg.RepeatLabel + ":" + m.msg.StateOff
	repStyle := m.styles.muted
	if m.repeatMode == 1 {
		repText = m.msg.RepeatLabel + ":" + m.msg.RepeatAll
		repStyle = m.styles.playingText
	} else if m.repeatMode == 2 {
		repText = m.msg.RepeatLabel + ":" + m.msg.RepeatOne
		repStyle = m.styles.playingText
	}

	volStr := fmt.Sprintf("%d%%", m.volume)
	if m.statusErr != "" {
		volStr = truncateWidth("Err: "+m.statusErr, 26)
	}
	sep := m.styles.muted.Render(" · ")
	likePart := ""
	if m.nowURI != "" {
		if m.isTrackLiked(m.nowURI, m.nowName, m.nowArtist) {
			likePart = m.styles.likedHeart.Render("♥") + sep
		} else {
			likePart = m.styles.muted.Render("♡") + sep
		}
	}
	statusText := likePart + shufStyle.Render(shufText) + sep + repStyle.Render(repText) + sep + m.styles.subtitle.Render(volStr)

	leftMax := maxInt(10, rightW-lipgloss.Width(statusText)-2)
	var line1Left string
	if m.toast != "" {
		line1Left = m.styles.playingText.Render(truncateWidth("✓ "+m.toast, leftMax))
	} else if m.backendStarting {
		line1Left = m.styles.muted.Render(truncateWidth(m.msg.EngineStarting, leftMax))
	} else if m.nowName == "" {
		line1Left = m.styles.muted.Render(truncateWidth(m.msg.EmptyPlaying, leftMax))
	} else {
		line1Left = m.styles.title.Render(truncateWidth(icon+" "+m.nowName, leftMax))
	}
	gap1 := maxInt(1, rightW-lipgloss.Width(line1Left)-lipgloss.Width(statusText))
	row1 := line1Left + strings.Repeat(" ", gap1) + statusText

	row2 := m.styles.subtitle.Render(truncateWidth(m.nowArtist, rightW))
	if m.nowAudio != "" {
		audioPart := m.styles.muted.Render(m.nowAudio)
		artMax := maxInt(8, rightW-lipgloss.Width(audioPart)-2)
		artPart := m.styles.subtitle.Render(truncateWidth(m.nowArtist, artMax))
		gap2 := maxInt(1, rightW-lipgloss.Width(artPart)-lipgloss.Width(audioPart))
		row2 = artPart + strings.Repeat(" ", gap2) + audioPart
	}

	barW := maxInt(12, rightW-16)
	fill := 0
	if m.durationMs > 0 {
		fill = int(m.posMs * int64(barW) / m.durationMs)
	}
	fill = clamp(fill, 0, barW)
	filledPart := m.styles.playingText.Render(strings.Repeat("━", fill) + "●")
	unfilledPart := m.styles.muted.Render(strings.Repeat("─", maxInt(0, barW-fill)))
	row3 := m.styles.subtitle.Render(formatMs(m.posMs)) + "  " + filledPart + unfilledPart + "  " + m.styles.muted.Render(formatMs(m.durationMs))

	if compact {
		// 矮终端紧凑模式：仅保留分隔线 + 歌名状态行 + 进度条，省去边框与底部提示以让出主区高度。
		topLine := m.styles.muted.Render(strings.Repeat("─", maxInt(10, m.width-2)))
		return lipgloss.NewStyle().Padding(0, 1).Width(m.width).Render(strings.Join([]string{topLine, row1, row3}, "\n"))
	}

	row4 := m.styles.muted.Render(truncateWidth(m.msg.HintBar, rightW))
	rightBlock := strings.Join([]string{row1, row2, row3, row4}, "\n")

	if !showMini {
		return m.styles.footer.Width(m.width - 2).Render(rightBlock)
	}

	coverBlock := m.nowMiniCoverArt
	if coverBlock == "" {
		coverBlock = emptyPlaceholder(8, 4)
	}
	body := lipgloss.JoinHorizontal(lipgloss.Top, coverBlock, "  ", rightBlock)
	return m.styles.footer.Width(m.width - 2).Render(body)
}

func (m Model) renderHelpModal() string {
	lines := []string{
		m.styles.title.Render(m.msg.HelpTitle),
		m.styles.muted.Render(strings.Repeat("─", 58)),
	}
	lines = append(lines, m.msg.HelpLines...)
	box := m.styles.panelFocus.Width(62).Render(strings.Join(lines, "\n"))
	return lipgloss.Place(m.width, m.height, lipgloss.Center, lipgloss.Center, box)
}

func (m Model) renderArtistPickerModal() string {
	lines := []string{
		m.styles.title.Render(truncateWidth(m.msg.ArtistPickerTitle, 52)),
		m.styles.muted.Render(strings.Repeat("─", 52)),
	}
	for i, a := range m.artistPicker {
		label := fmt.Sprintf("  %s", truncateWidth(a.Name, 46))
		if i == m.pickerCursor {
			lines = append(lines, m.styles.selectedRow.Render(padRight("▶ "+a.Name, 50)))
		} else {
			lines = append(lines, m.styles.subtitle.Render(label))
		}
	}
	box := m.styles.panelFocus.Width(54).Render(strings.Join(lines, "\n"))
	return lipgloss.Place(m.width, m.height, lipgloss.Center, lipgloss.Center, box)
}

func scrollOffset(cursor, maxRows, total int) int {
	if total <= maxRows || cursor < maxRows {
		return 0
	}
	return minInt(cursor-maxRows+1, total-maxRows)
}
