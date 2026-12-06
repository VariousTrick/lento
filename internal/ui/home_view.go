package ui

import (
	"image"
	"strings"

	"github.com/charmbracelet/lipgloss"

	"lento/internal/spotify"
)

const (
	homeKittyBaseID = 100
	homeKittyMaxID  = 160
)

type homePlacement struct {
	cardURL string
	row     int // 1-based 终端行
	col     int // 1-based 终端列
}

// layoutHomeGrid 计算主页卡片网格的文本内容以及当前屏幕可见卡片的封面绘制坐标。
func (m Model) layoutHomeGrid(startCol, startRow, innerW, innerH int) (string, []homePlacement) {
	if len(m.homeSections) == 0 {
		return m.styles.muted.Render(m.msg.Loading), nil
	}

	cols := 2
	if innerW >= 96 {
		cols = 3
	}
	cardW := maxInt(24, (innerW-(cols-1)*2)/cols)
	const coverCols = 8
	const coverRows = 4
	// cardW 含左右边框(2)+左右内边距(2)，文本区还要扣除封面(8)与间隔(1)。
	textW := maxInt(10, cardW-coverCols-5)
	infoStyle := lipgloss.NewStyle().Width(textW).MaxHeight(coverRows)

	type lineEntry struct {
		text       string
		placements []homePlacement
	}

	var entries []lineEntry
	cursorLine := 0
	globalIdx := 0

	for sIdx, sec := range m.homeSections {
		if sIdx > 0 {
			entries = append(entries, lineEntry{text: ""})
		}
		if sec.Title != "" {
			entries = append(entries, lineEntry{
				text: m.styles.title.Render("▎ " + truncateWidth(sec.Title, innerW-2)),
			})
		}

		var rowCards []string
		var rowPlaces []homePlacement
		rowHasCursor := false

		flushRow := func() {
			if len(rowCards) == 0 {
				return
			}
			if rowHasCursor {
				cursorLine = len(entries)
			}
			joined := lipgloss.JoinHorizontal(lipgloss.Top, rowCards...)
			lines := strings.Split(joined, "\n")
			for i, l := range lines {
				var ps []homePlacement
				// 卡片顶部有 1 行边框/留白，故封面实际起始于第 1 行（0-based index=1）。
				if i == 1 {
					ps = rowPlaces
				}
				entries = append(entries, lineEntry{text: l, placements: ps})
			}
			// 每行卡片之间保留 1 行呼吸留白，避免上下封面粘连。
			entries = append(entries, lineEntry{text: ""})
			rowCards = nil
			rowPlaces = nil
			rowHasCursor = false
		}

		for colIdx, c := range sec.Cards {
			cIdx := colIdx % cols
			// 卡片内部左侧有边框(1)+内边距(1)共 2 列，且卡片间以 "  " 分隔？
			// JoinHorizontal 无间隔时，每列宽为 cardW（已含边框 2 列，即 lipgloss Width=cardW-2）。
			cardX := startCol + cIdx*cardW + 2

			coverBlock := emptyPlaceholder(coverCols, coverRows)
			if m.coverProto == ProtoHalfBlock {
				if img := m.homeCovers[c.CoverURL]; img != nil {
					coverBlock = encodeHalfBlock(img, coverCols, coverRows)
				}
			}

			t1 := truncateWidth(c.Title, textW)
			t2 := truncateWidth(c.Subtitle, textW)
			if t2 == "" {
				t2 = " "
			}
			infoBlock := infoStyle.Render(lipgloss.JoinVertical(lipgloss.Left,
				m.styles.title.Render(t1),
				m.styles.muted.Render(t2),
			))
			cardBody := lipgloss.JoinHorizontal(lipgloss.Top, coverBlock, " ", infoBlock)

			style := m.styles.card
			if globalIdx == m.homeCursor && m.focus == focusMain {
				style = m.styles.cardFocus
				rowHasCursor = true
			}
			rowCards = append(rowCards, style.Width(cardW-2).Render(cardBody))
			if c.CoverURL != "" {
				rowPlaces = append(rowPlaces, homePlacement{
					cardURL: c.CoverURL,
					col:     cardX,
				})
			}
			globalIdx++
			if len(rowCards) == cols {
				flushRow()
			}
		}
		flushRow()
	}

	start := scrollOffset(cursorLine, innerH, len(entries))
	end := minInt(len(entries), start+innerH)

	var outLines []string
	var visible []homePlacement
	for idx := start; idx < end; idx++ {
		outLines = append(outLines, entries[idx].text)
		// 只有整张 4 行高封面完全落在可视区域内时才绘制，避免半截裁切。
		if len(entries[idx].placements) > 0 && idx+coverRows <= end {
			screenRow := startRow + (idx - start)
			for _, p := range entries[idx].placements {
				p.row = screenRow
				visible = append(visible, p)
			}
		}
	}
	return strings.Join(outLines, "\n"), visible
}

var lastDrawnHome []homePlacement

func sameHomePlacements(a, b []homePlacement, covers map[string]image.Image) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
		if covers == nil || covers[a[i].cardURL] == nil {
			return false
		}
	}
	return len(a) > 0
}

func (m Model) drawHomeCoverGraphics(visible []homePlacement) {
	if m.coverProto == ProtoHalfBlock || m.view != viewHome || m.showHelp {
		return
	}
	// 仅当屏幕滚动、缩放或新封面下载完成导致坐标/内容变化时才重绘，移动光标不闪烁。
	if sameHomePlacements(lastDrawnHome, visible, m.homeCovers) {
		return
	}
	if m.coverProto == ProtoKitty {
		deleteKittyCoverRange(homeKittyBaseID, homeKittyMaxID)
	}
	drawn := make([]homePlacement, 0, len(visible))
	for i, p := range visible {
		id := homeKittyBaseID + i
		if id > homeKittyMaxID {
			break
		}
		var img image.Image
		if m.homeCovers != nil {
			img = m.homeCovers[p.cardURL]
		}
		if img == nil {
			continue
		}
		if m.coverProto == ProtoKitty {
			drawKittyCover(img, id, p.row, p.col, 8, 4)
		} else if m.coverProto == ProtoSixel {
			drawSixelCover(img, p.row, p.col, 8, 4)
		}
		drawn = append(drawn, p)
	}
	lastDrawnHome = drawn
}

// collectMissingHomeCoverURLs 收集所有尚未缓存的主页封面 URL（不设硬性人数上限，支持翻到底部全部加载）。
func collectMissingHomeCoverURLs(sections []spotify.HomeSection, cache map[string]image.Image, loading map[string]bool) []string {
	var urls []string
	seen := make(map[string]bool)
	for _, sec := range sections {
		for _, c := range sec.Cards {
			if c.CoverURL == "" || seen[c.CoverURL] {
				continue
			}
			if cache != nil && cache[c.CoverURL] != nil {
				continue
			}
			if loading != nil && loading[c.CoverURL] {
				continue
			}
			seen[c.CoverURL] = true
			urls = append(urls, c.CoverURL)
		}
	}
	return urls
}
