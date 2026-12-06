package ui

import (
	"fmt"
	"image"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"lento/internal/lyrics"
)

const (
	lyricsBgKittyID    = 10
	lyricsTextKittyID  = 11
	lyricsCoverKittyID = 1
)

var (
	lastLyricsBgKey      string
	lastLyricsTextKey    string
	pendingLyricsBgKey   string
	pendingLyricsTextKey string
)

// lyricsLayout 计算全屏沉浸歌词页的左右区坐标，供文本排版与 Kitty 图形层共用。
type lyricsLayout struct {
	showCoverCol bool
	safeH        int
	leftAreaW    int
	leftBoxW     int
	coverRow     int
	coverCol     int
	coverCols    int
	coverRows    int
	rightRow     int
	rightCol     int
	rightCols    int
	rightRows    int
}

func (m Model) computeLyricsLayout(w, h int) lyricsLayout {
	// 底部预留 1 行安全缓冲，避免 AltScreen 末行触边滚动导致进度条残影。
	safeH := maxInt(8, h-1)
	showCoverCol := w >= 76 && m.nowName != ""

	coverCols, coverRows := 28, 14
	if h >= 36 && w >= 120 {
		coverCols, coverRows = 34, 17
	}

	if !showCoverCol {
		return lyricsLayout{
			showCoverCol: false,
			safeH:        safeH,
			rightRow:     2,
			rightCol:     5,
			rightCols:    maxInt(20, w-10),
			rightRows:    maxInt(8, safeH-2),
		}
	}

	leftAreaW := maxInt(38, w*42/100)
	leftBoxW := minInt(38, leftAreaW-4)
	metaRows := 2 // 歌名 + 歌手
	if m.nowAlbum != "" {
		metaRows++
	}
	// 左区总行数：封面 + 空行 + 歌名/歌手/(专辑) + 空行 + 进度条 + 控制图标
	leftBlockH := coverRows + 1 + metaRows + 1 + 2
	topOffset := maxInt(0, (safeH-leftBlockH)/2)
	coverRow := topOffset + 1
	coverCol := maxInt(3, (leftAreaW-coverCols)/2+1)

	rightCol := leftAreaW + 2
	rightCols := maxInt(20, w-rightCol-2)
	return lyricsLayout{
		showCoverCol: true,
		safeH:        safeH,
		leftAreaW:    leftAreaW,
		leftBoxW:     leftBoxW,
		coverRow:     coverRow,
		coverCol:     coverCol,
		coverCols:    coverCols,
		coverRows:    coverRows,
		rightRow:     2,
		rightCol:     rightCol,
		rightCols:    rightCols,
		rightRows:    maxInt(8, safeH-2),
	}
}

func (m Model) renderLyricsPage(w, h int) string {
	lay := m.computeLyricsLayout(w, h)
	useKittyText := m.coverProto == ProtoKitty && getLyricsFont() != nil && len(m.lyricsLines) > 0 && !m.lyricsLoading && m.nowName != ""

	if !lay.showCoverCol {
		if useKittyText {
			return ""
		}
		lines := m.renderLyricsFallbackLines(lay.rightCols, lay.safeH)
		return lipgloss.Place(w-1, lay.safeH, lipgloss.Center, lipgloss.Center, strings.Join(lines, "\n"))
	}

	leftColView := m.renderLyricsLeftCol(lay)
	if useKittyText {
		// Kitty RGBA 图层直接接管右侧大字渲染，不再拼接右侧空白字符，避免超宽折行。
		return leftColView
	}

	rightLines := m.renderLyricsFallbackLines(lay.rightCols, lay.safeH)
	rightColView := strings.Join(rightLines, "\n")
	return lipgloss.JoinHorizontal(lipgloss.Top, leftColView, rightColView)
}

func (m Model) renderLyricsLeftCol(lay lyricsLayout) string {
	var blk []string
	coverSpace := m.lyricsCoverArt
	if m.coverProto != ProtoHalfBlock {
		coverSpace = emptyPlaceholder(lay.coverCols, lay.coverRows)
	}
	if coverSpace != "" {
		pad := maxInt(0, (lay.leftBoxW-lay.coverCols)/2)
		for _, line := range strings.Split(coverSpace, "\n") {
			blk = append(blk, strings.Repeat(" ", pad)+line)
		}
		blk = append(blk, "")
	}

	blk = append(blk, lipgloss.PlaceHorizontal(lay.leftBoxW, lipgloss.Center,
		m.styles.title.Render(truncateWidth(m.nowName, lay.leftBoxW))))
	blk = append(blk, lipgloss.PlaceHorizontal(lay.leftBoxW, lipgloss.Center,
		m.styles.subtitle.Render(truncateWidth(m.nowArtist, lay.leftBoxW))))
	if m.nowAlbum != "" {
		blk = append(blk, lipgloss.PlaceHorizontal(lay.leftBoxW, lipgloss.Center,
			m.styles.muted.Render(truncateWidth(m.nowAlbum, lay.leftBoxW))))
	}
	blk = append(blk, "")

	// 极简进度条（总宽度严格不超过 leftBoxW，防止折行产生多余进度条）
	barW := maxInt(8, lay.leftBoxW-15)
	fill := 0
	if m.durationMs > 0 {
		fill = clamp(int(m.posMs*int64(barW)/m.durationMs), 0, barW)
	}
	bar := m.styles.playingText.Render(strings.Repeat("━", fill)+"●") +
		m.styles.muted.Render(strings.Repeat("─", maxInt(0, barW-fill)))
	prog := m.styles.subtitle.Render(formatMs(m.posMs)) + " " + bar + " " + m.styles.muted.Render(formatMs(m.durationMs))
	blk = append(blk, lipgloss.PlaceHorizontal(lay.leftBoxW, lipgloss.Center, prog))

	likeIcon := m.styles.muted.Render("♡")
	if m.isTrackLiked(m.nowURI, m.nowName, m.nowArtist) {
		likeIcon = m.styles.likedHeart.Render("♥")
	}
	playIcon := "▶"
	if !m.playing {
		playIcon = "⏸"
	}
	shufIcon := m.styles.muted.Render("⇄")
	if m.shuffle {
		shufIcon = m.styles.playingText.Render("⇄")
	}
	repIcon := m.styles.muted.Render("↻")
	if m.repeatMode == 1 {
		repIcon = m.styles.playingText.Render("↻")
	} else if m.repeatMode == 2 {
		repIcon = m.styles.playingText.Render("↻1")
	}
	ctrl := fmt.Sprintf("%s   %s   %s   %s   %s",
		likeIcon, shufIcon, m.styles.title.Render(playIcon), repIcon, m.styles.muted.Render("[Esc/L]"))
	blk = append(blk, lipgloss.PlaceHorizontal(lay.leftBoxW, lipgloss.Center, ctrl))

	leftContent := strings.Join(blk, "\n")
	// 精确使用与 coverRow 完全相同的顶部空行数（coverRow - 1），避免与 Kitty 封面错位或遮挡歌名。
	topPad := maxInt(0, lay.coverRow-1)
	var out []string
	for i := 0; i < topPad; i++ {
		out = append(out, strings.Repeat(" ", lay.leftAreaW))
	}
	leftPad := maxInt(0, (lay.leftAreaW-lay.leftBoxW)/2)
	for _, line := range strings.Split(leftContent, "\n") {
		if len(out) >= lay.safeH {
			break
		}
		out = append(out, strings.Repeat(" ", leftPad)+line)
	}
	for len(out) < lay.safeH {
		out = append(out, strings.Repeat(" ", lay.leftAreaW))
	}
	return strings.Join(out, "\n")
}

func (m Model) lyricsAnchorIndex() int {
	if len(m.lyricsLines) == 0 {
		return 0
	}
	if m.lyricsCursor >= 0 && m.lyricsCursor < len(m.lyricsLines) {
		return m.lyricsCursor
	}
	return maxInt(0, lyrics.ActiveIndex(m.lyricsLines, m.posMs))
}

func (m Model) renderLyricsFallbackLines(colW, totalH int) []string {
	var msgText string
	switch {
	case m.nowName == "":
		msgText = m.msg.EmptyPlaying
	case m.lyricsLoading:
		msgText = m.msg.LyricsLoading
	case len(m.lyricsLines) == 0:
		msgText = m.msg.LyricsEmpty
	}
	if msgText != "" {
		centered := lipgloss.Place(colW, totalH, lipgloss.Center, lipgloss.Center, m.styles.muted.Render(msgText))
		return strings.Split(centered, "\n")
	}

	active := m.lyricsAnchorIndex()
	from := maxInt(0, active-m.cfg.LyricsPrevLines)
	to := minInt(len(m.lyricsLines)-1, active+m.cfg.LyricsNextLines)

	var body []string
	for i := from; i <= to; i++ {
		txt := strings.TrimSpace(m.lyricsLines[i].Words)
		if txt == "" {
			txt = "♪"
		}
		if i == active && m.lyricsCursor >= 0 {
			txt = fmt.Sprintf("[%s] %s", formatMs(m.lyricsLines[i].StartMs), txt)
		}
		txt = truncateWidth(txt, maxInt(10, colW-4))
		switch {
		case i == active:
			if m.lyricsCursor >= 0 {
				body = append(body, m.styles.playingText.Render(txt))
			} else {
				body = append(body, m.styles.title.Render(txt))
			}
		case i == active+1 || i == active-1:
			body = append(body, m.styles.subtitle.Render(txt))
		default:
			body = append(body, m.styles.muted.Render(txt))
		}
		if i < to {
			body = append(body, "")
		}
	}
	centered := lipgloss.Place(colW, totalH, lipgloss.Center, lipgloss.Center, strings.Join(body, "\n"))
	return strings.Split(centered, "\n")
}

// drawLyricsGraphics 在全屏歌词页绘制左侧大封面，并把背景模糊与大字光栅化派发到后台协程执行。
func (m Model) drawLyricsGraphics() tea.Cmd {
	lay := m.computeLyricsLayout(m.width, m.height)

	var cmds []tea.Cmd
	if m.coverProto == ProtoKitty {
		if cmd := m.drawLyricsBgKitty(); cmd != nil {
			cmds = append(cmds, cmd)
		}
		if cmd := m.drawLyricsTextKitty(lay); cmd != nil {
			cmds = append(cmds, cmd)
		}
	}

	if lay.showCoverCol && m.nowCoverImg != nil {
		if m.coverProto == ProtoKitty {
			drawKittyRGB(m.nowCoverImg, lyricsCoverKittyID, lay.coverRow, lay.coverCol, lay.coverCols, lay.coverRows, 1, 480)
		} else if m.coverProto == ProtoSixel {
			drawSixelCover(m.nowCoverImg, lay.coverRow, lay.coverCol, lay.coverCols, lay.coverRows)
		}
	} else if m.coverProto == ProtoKitty {
		deleteKittyCoverByID(lyricsCoverKittyID)
	}
	return tea.Batch(cmds...)
}

func (m Model) pickLyricsBgSource() (image.Image, string) {
	switch m.cfg.LyricsBg {
	case "off":
		return nil, "off"
	case "cover":
		if m.nowCoverImg != nil {
			return m.nowCoverImg, "cover:" + m.nowCoverURL
		}
		return nil, "off"
	default: // "artist" 优先使用艺人图，未获取到时自动平滑回退到专辑封面
		if m.nowArtistBgImg != nil {
			return m.nowArtistBgImg, "artist:" + m.nowArtistBgURL
		}
		if m.nowCoverImg != nil {
			return m.nowCoverImg, "fallback-cover:" + m.nowCoverURL
		}
		return nil, "off"
	}
}

func (m Model) drawLyricsBgKitty() tea.Cmd {
	src, srcKey := m.pickLyricsBgSource()
	if src == nil {
		if lastLyricsBgKey != "" {
			deleteKittyCoverByID(lyricsBgKittyID)
			lastLyricsBgKey = ""
		}
		pendingLyricsBgKey = ""
		return nil
	}
	key := fmt.Sprintf("%s:%dx%d:b%d", srcKey, m.width, m.height, m.cfg.LyricsBgBlur)
	if key == lastLyricsBgKey || key == pendingLyricsBgKey {
		return nil
	}
	pendingLyricsBgKey = key
	w, h, blur := m.width, m.height, m.cfg.LyricsBgBlur
	cw, ch := terminalCellPixelSize(w, h)
	winPxW := float64(maxInt(1, w)) * cw
	winPxH := float64(maxInt(1, h)) * ch
	// 严格保持画布宽高比与当前终端真实物理像素宽高比一致，仅按单一比例系数等比限幅。
	scale := 1.0
	if winPxW > 1440 {
		if s := 1440.0 / winPxW; s < scale {
			scale = s
		}
	}
	if winPxH > 900 {
		if s := 900.0 / winPxH; s < scale {
			scale = s
		}
	}
	bgW := maxInt(160, int(winPxW*scale+0.5))
	bgH := maxInt(90, int(winPxH*scale+0.5))
	return func() tea.Msg {
		blurred := buildBlurredBackdrop(src, bgW, bgH, blur)
		return lyricsBgPreparedMsg{key: key, img: blurred, w: w, h: h}
	}
}

func (m Model) drawLyricsTextKitty(lay lyricsLayout) tea.Cmd {
	if getLyricsFont() == nil || len(m.lyricsLines) == 0 || m.lyricsLoading || m.nowName == "" {
		if lastLyricsTextKey != "" {
			deleteKittyCoverByID(lyricsTextKittyID)
			lastLyricsTextKey = ""
		}
		pendingLyricsTextKey = ""
		return nil
	}

	active := m.lyricsAnchorIndex()
	prevFrom := maxInt(0, active-m.cfg.LyricsPrevLines)
	var prevLines []string
	for i := prevFrom; i < active; i++ {
		prevLines = append(prevLines, m.lyricsLines[i].Words)
	}

	cur := m.lyricsLines[active].Words
	if m.lyricsCursor >= 0 {
		cur = fmt.Sprintf("[%s] %s", formatMs(m.lyricsLines[active].StartMs), strings.TrimSpace(cur))
	}
	nextTo := minInt(len(m.lyricsLines)-1, active+m.cfg.LyricsNextLines)
	var nextLines []string
	for i := active + 1; i <= nextTo; i++ {
		nextLines = append(nextLines, m.lyricsLines[i].Words)
	}

	cw, ch := terminalCellPixelSize(m.width, m.height)
	pxW := clamp(int(float64(lay.rightCols)*cw), 400, 1800)
	pxH := clamp(int(float64(lay.rightRows)*ch), 300, 1400)

	key := fmt.Sprintf("%s:%d:%t:%dx%d:%d-%d:%d-%d",
		m.lyricsTrackURI, active, m.lyricsCursor >= 0, pxW, pxH, m.cfg.LyricsPrevLines, m.cfg.LyricsNextLines, lay.rightRow, lay.rightCol)
	if key == lastLyricsTextKey || key == pendingLyricsTextKey {
		return nil
	}
	pendingLyricsTextKey = key

	return func() tea.Msg {
		canvas := renderLyricsLinesRGBA(prevLines, cur, nextLines, pxW, pxH)
		return lyricsTextPreparedMsg{
			key:  key,
			img:  canvas,
			row:  lay.rightRow,
			col:  lay.rightCol,
			cols: lay.rightCols,
			rows: lay.rightRows,
		}
	}
}

func clearLyricsKittyLayers() {
	if lastLyricsBgKey != "" {
		deleteKittyCoverByID(lyricsBgKittyID)
		lastLyricsBgKey = ""
	}
	if lastLyricsTextKey != "" {
		deleteKittyCoverByID(lyricsTextKittyID)
		lastLyricsTextKey = ""
	}
	pendingLyricsBgKey = ""
	pendingLyricsTextKey = ""
}
