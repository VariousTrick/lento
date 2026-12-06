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
	cols    int
	rows    int
}

// layoutHomeGrid 计算主页“左侧分组清单 + 右侧高清预览区”的文本排版与当前选中项封面坐标。
func (m Model) layoutHomeGrid(startCol, startRow, innerW, innerH int) (string, []homePlacement) {
	if len(m.homeSections) == 0 {
		return m.styles.muted.Render(m.msg.Loading), nil
	}

	showPreview := innerW >= 66
	listW := innerW
	previewW := 0
	if showPreview {
		listW = maxInt(30, innerW*56/100)
		previewW = maxInt(24, innerW-listW-3)
	}

	type listLine struct {
		text string
	}
	var lines []listLine
	cursorLine := 0
	globalIdx := 0

	selectedSecTitle := ""
	var selectedCard spotify.HomeCard
	hasSelected := false

	for sIdx, sec := range m.homeSections {
		if sIdx > 0 {
			lines = append(lines, listLine{text: ""})
		}
		if sec.Title != "" {
			lines = append(lines, listLine{
				text: m.styles.title.Render("▎ " + truncateWidth(sec.Title, listW-2)),
			})
		}
		for _, c := range sec.Cards {
			isFocused := m.focus == focusMain && globalIdx == m.homeCursor
			if isFocused || (!hasSelected && globalIdx == m.homeCursor) {
				selectedSecTitle = sec.Title
				selectedCard = c
				hasSelected = true
				cursorLine = len(lines)
			}

			prefix := "  "
			if isFocused {
				prefix = "▶ "
			}
			rowStr := padRight(prefix+c.Title, listW)
			if isFocused {
				lines = append(lines, listLine{text: m.styles.selectedRow.Render(rowStr)})
			} else if globalIdx == m.homeCursor {
				lines = append(lines, listLine{text: m.styles.playingText.Render(rowStr)})
			} else {
				lines = append(lines, listLine{text: m.styles.subtitle.Render(rowStr)})
			}
			globalIdx++
		}
	}

	totalLines := len(lines)
	viewStart := 0
	if totalLines > innerH {
		viewStart = clamp(cursorLine-innerH/2, 0, totalLines-innerH)
	}
	var leftCol []string
	for i := viewStart; i < totalLines && len(leftCol) < innerH; i++ {
		leftCol = append(leftCol, lines[i].text)
	}
	for len(leftCol) < innerH {
		leftCol = append(leftCol, strings.Repeat(" ", listW))
	}

	if !showPreview || !hasSelected {
		return strings.Join(leftCol, "\n"), nil
	}

	// 右侧高清预览区：单张大图 + 完整标题与简介（不截断）
	const covCols, covRows = 24, 12
	var rightLines []string
	var placements []homePlacement

	coverCol := startCol + listW + 3 + maxInt(0, (previewW-covCols)/2)
	coverRow := startRow + 1

	if m.coverProto == ProtoHalfBlock {
		if img := m.homeCovers[selectedCard.CoverURL]; img != nil {
			pad := strings.Repeat(" ", maxInt(0, (previewW-covCols)/2))
			for _, ln := range strings.Split(encodeHalfBlock(img, covCols, covRows), "\n") {
				rightLines = append(rightLines, pad+ln)
			}
		} else {
			rightLines = append(rightLines, strings.Split(emptyPlaceholder(covCols, covRows), "\n")...)
		}
	} else {
		rightLines = append(rightLines, strings.Split(emptyPlaceholder(covCols, covRows), "\n")...)
		if selectedCard.CoverURL != "" {
			placements = append(placements, homePlacement{
				cardURL: selectedCard.CoverURL,
				row:     coverRow,
				col:     coverCol,
				cols:    covCols,
				rows:    covRows,
			})
		}
	}

	rightLines = append(rightLines, "")
	if selectedSecTitle != "" {
		rightLines = append(rightLines, m.styles.playingText.Render(truncateWidth(selectedSecTitle, previewW)))
	}
	titleBox := lipgloss.NewStyle().Width(previewW).Render(m.styles.title.Render(selectedCard.Title))
	rightLines = append(rightLines, strings.Split(titleBox, "\n")...)
	if selectedCard.Subtitle != "" {
		rightLines = append(rightLines, "")
		subBox := lipgloss.NewStyle().Width(previewW).Render(m.styles.subtitle.Render(selectedCard.Subtitle))
		rightLines = append(rightLines, strings.Split(subBox, "\n")...)
	}
	rightLines = append(rightLines, "")
	rightLines = append(rightLines, m.styles.muted.Render(truncateWidth(m.msg.HomePreviewHint, previewW)))

	// 在空出首行对齐 coverRow = startRow + 1 后填充到 innerH
	paddedRight := append([]string{""}, rightLines...)
	for len(paddedRight) < innerH {
		paddedRight = append(paddedRight, "")
	}
	if len(paddedRight) > innerH {
		paddedRight = paddedRight[:innerH]
	}

	leftBlock := lipgloss.NewStyle().Width(listW).Render(strings.Join(leftCol, "\n"))
	sepCol := strings.Repeat(" │ \n", innerH)
	sepCol = strings.TrimSuffix(sepCol, "\n")
	sepBlock := m.styles.muted.Render(sepCol)
	rightBlock := lipgloss.NewStyle().Width(previewW).Render(strings.Join(paddedRight, "\n"))

	return lipgloss.JoinHorizontal(lipgloss.Top, leftBlock, sepBlock, rightBlock), placements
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
		if covers[a[i].cardURL] == nil {
			return false
		}
	}
	return true
}

// drawHomeCoverGraphics 仅绘制当前主页选中项的高清预览大封面（Kitty imageID=100）。
func (m Model) drawHomeCoverGraphics(visible []homePlacement) {
	if m.coverProto == ProtoHalfBlock {
		return
	}
	if m.coverProto == ProtoKitty && sameHomePlacements(lastDrawnHome, visible, m.homeCovers) {
		return
	}
	if m.coverProto == ProtoKitty {
		deleteKittyCoverRange(homeKittyBaseID, homeKittyMaxID)
	}
	for idx, p := range visible {
		if idx > homeKittyMaxID-homeKittyBaseID {
			break
		}
		img := m.homeCovers[p.cardURL]
		if img == nil {
			continue
		}
		if m.coverProto == ProtoKitty {
			drawKittyCover(img, homeKittyBaseID+idx, p.row, p.col, p.cols, p.rows)
		} else if m.coverProto == ProtoSixel {
			drawSixelCover(img, p.row, p.col, p.cols, p.rows)
		}
	}
	if m.coverProto == ProtoKitty {
		lastDrawnHome = append([]homePlacement(nil), visible...)
	}
}

// jumpHomeSection 在主页分组清单中按分组快速跳转到上一组或下一组首项。
func (m *Model) jumpHomeSection(delta int) {
	if len(m.homeSections) == 0 || len(m.homeCards) == 0 {
		return
	}
	var starts []int
	idx := 0
	curSec := 0
	for sIdx, sec := range m.homeSections {
		if len(sec.Cards) == 0 {
			continue
		}
		starts = append(starts, idx)
		if m.homeCursor >= idx && m.homeCursor < idx+len(sec.Cards) {
			curSec = len(starts) - 1
		}
		idx += len(sec.Cards)
		_ = sIdx
	}
	if len(starts) == 0 {
		return
	}
	target := clamp(curSec+delta, 0, len(starts)-1)
	m.homeCursor = starts[target]
}

// collectMissingHomeCoverURLs 收集尚未加载或缓存的新主页封面 URL。
func collectMissingHomeCoverURLs(sections []spotify.HomeSection, cache map[string]image.Image, loading map[string]bool) []string {
	var urls []string
	seen := make(map[string]bool)
	for _, sec := range sections {
		for _, c := range sec.Cards {
			if c.CoverURL == "" || seen[c.CoverURL] {
				continue
			}
			if cache[c.CoverURL] != nil || loading[c.CoverURL] {
				continue
			}
			seen[c.CoverURL] = true
			urls = append(urls, c.CoverURL)
		}
	}
	return urls
}
