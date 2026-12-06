package ui

import (
	"time"

	tea "github.com/charmbracelet/bubbletea"
)

func (m Model) cleanupLeftoverKittyLayers(nextView mainView) {
	if m.coverProto != ProtoKitty {
		return
	}
	if nextView != viewLyrics {
		clearLyricsKittyLayers()
	}
}

func (m *Model) refreshCoverRender() {
	if m.nowCoverImg == nil || m.coverProto == ProtoNone {
		m.nowCoverArt = ""
		m.nowMiniCoverArt = ""
		m.lyricsCoverArt = ""
		return
	}
	if m.coverProto == ProtoHalfBlock {
		m.nowCoverArt = encodeHalfBlock(m.nowCoverImg, 24, 12)
		m.nowMiniCoverArt = encodeHalfBlock(m.nowCoverImg, 8, 4)
		if m.view == viewLyrics {
			m.lyricsCoverArt = encodeHalfBlock(m.nowCoverImg, 28, 14)
		} else {
			m.lyricsCoverArt = ""
		}
		return
	}
	m.nowCoverArt = emptyPlaceholder(24, 12)
	m.nowMiniCoverArt = emptyPlaceholder(8, 4)
	m.lyricsCoverArt = emptyPlaceholder(28, 14)
}

func (m Model) drawCoverGraphicIfVisible() tea.Cmd {
	if m.showHelp || len(m.artistPicker) > 0 || m.coverProto == ProtoHalfBlock || m.coverProto == ProtoNone {
		return nil
	}

	// 独立全屏歌词页（模糊背景 + 左侧大封面 + 右侧大字歌词）
	if m.view == viewLyrics {
		if m.coverProto == ProtoKitty {
			deleteKittyCoverByID(2)
		}
		return m.drawLyricsGraphics()
	}

	if m.coverProto == ProtoKitty {
		clearLyricsKittyLayers()
	}

	// 1. 右栏大封面（imageID=1）
	if m.nowCoverImg != nil && !m.hideRight && m.width >= 120 && m.height >= 26 {
		col := m.width - 27
		row := 7
		if col >= 1 {
			if m.coverProto == ProtoKitty {
				drawKittyCover(m.nowCoverImg, 1, row, col, 24, 12)
			} else if m.coverProto == ProtoSixel {
				drawSixelCover(m.nowCoverImg, row, col, 24, 12, m.width, m.height)
			}
		}
	} else if m.coverProto == ProtoKitty {
		deleteKittyCoverByID(1)
	}

	// 2. 底栏左侧小封面（imageID=2）
	if m.nowCoverImg != nil && m.width >= 60 && m.height >= 26 {
		miniRow := m.height - 4
		miniCol := 3
		if m.coverProto == ProtoKitty {
			drawKittyCover(m.nowCoverImg, 2, miniRow, miniCol, 8, 4)
		} else if m.coverProto == ProtoSixel {
			drawSixelCover(m.nowCoverImg, miniRow, miniCol, 8, 4, m.width, m.height)
		}
	}
	return nil
}

func (m Model) redrawIfHome() tea.Cmd {
	if m.view != viewLyrics {
		return nil
	}
	return m.scheduleGraphicRedraw()
}

func (m Model) scheduleGraphicRedraw() tea.Cmd {
	if m.coverProto == ProtoHalfBlock || m.coverProto == ProtoNone {
		return nil
	}
	return tea.Tick(30*time.Millisecond, func(time.Time) tea.Msg {
		return drawGraphicMsg{}
	})
}
