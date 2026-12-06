package ui

import (
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
)

func (m Model) handleMouse(msg tea.MouseMsg) (tea.Model, tea.Cmd) {
	if msg.Action != tea.MouseActionPress {
		return m, nil
	}

	switch msg.Button {
	case tea.MouseButtonWheelUp:
		m.focusByX(msg.X)
		m.moveCursor(-2)
		return m, nil
	case tea.MouseButtonWheelDown:
		m.focusByX(msg.X)
		m.moveCursor(2)
		return m, m.maybeLoadMoreTracks()
	case tea.MouseButtonLeft:
		return m.handleLeftClick(msg.X, msg.Y)
	}
	return m, nil
}

func (m *Model) focusByX(x int) {
	if !m.hideLeft && m.width >= 85 && x < 26 {
		m.focus = focusLibrary
		return
	}
	m.focus = focusMain
}

func (m Model) handleLeftClick(x, y int) (tea.Model, tea.Cmd) {
	// 1. 顶栏点击（第 0~2 行）：切换视图标签或激活搜索框。
	if y <= 2 {
		if x >= 2 && x <= 12 {
			m.view = viewHome
			m.focus = focusMain
			return m, m.scheduleGraphicRedraw()
		}
		if x >= 13 && x <= 23 {
			m.view = viewQueue
			m.focus = focusMain
			return m, m.cmdLoadQueue()
		}
		if x >= 24 && x <= 35 {
			m.view = viewSettings
			m.focus = focusMain
			return m, nil
		}
		if x >= 36 {
			m.searching = true
			m.searchInput.Focus()
			m.view = viewSearch
			return m, textinput.Blink
		}
		return m, nil
	}

	// 2. 底栏点击（最后 4 行）：点击控制按钮或进度条精确 Seek。
	if y >= m.height-4 {
		return m.handleFooterClick(x, y)
	}

	// 3. 左栏点击（音乐库列表，从面板内第 4 行开始为数据行）。
	if !m.hideLeft && m.width >= 85 && x < 26 {
		m.focus = focusLibrary
		rowIdx := y - 7
		items := m.filteredLibrary()
		if rowIdx >= 0 {
			start := scrollOffset(m.libCursor, maxInt(1, m.height-12), len(items))
			targetIdx := start + rowIdx
			if targetIdx >= 0 && targetIdx < len(items) {
				m.libCursor = targetIdx
				return m.handleEnter()
			}
		}
		return m, nil
	}

	// 4. 中栏点击（曲目列表 / 设置项）。
	m.focus = focusMain
	if m.view == viewPlaylist || m.view == viewSearch {
		rowIdx := y - 7
		if rowIdx >= 0 {
			start := scrollOffset(m.trackCursor, maxInt(1, m.height-12), len(m.tracks))
			targetIdx := start + rowIdx
			if targetIdx >= 0 && targetIdx < len(m.tracks) {
				m.trackCursor = targetIdx
				return m.handleEnter()
			}
		}
	}
	if m.view == viewSettings {
		rowIdx := y - 6
		if rowIdx >= 0 && rowIdx < settingsItemCount {
			m.settingCursor = rowIdx
			m.cycleSetting(1)
		}
	}
	return m, nil
}

func (m Model) handleFooterClick(x, y int) (tea.Model, tea.Cmd) {
	if m.backend == nil {
		return m, nil
	}
	// 底栏第 1 行（m.height-4）为按钮行，第 2 行（m.height-3）为进度条。
	if y == m.height-4 {
		center := m.width / 2
		switch {
		case x >= center-10 && x <= center-7:
			m.shuffle = !m.shuffle
			_ = m.backend.SetShuffle(m.ctx, m.shuffle)
		case x >= center-5 && x <= center-3:
			_ = m.backend.Prev(m.ctx)
		case x >= center-1 && x <= center+1:
			_ = m.backend.PlayPause(m.ctx)
		case x >= center+3 && x <= center+5:
			_ = m.backend.Next(m.ctx)
		case x >= center+7 && x <= center+10:
			m.repeat = !m.repeat
			_ = m.backend.SetRepeat(m.ctx, m.repeat)
		}
		return m, nil
	}

	if y == m.height-3 && m.durationMs > 0 {
		// 进度条左右各留 10 列边距（mm:ss + 边框）。
		barStart := 10
		barEnd := m.width - 10
		if x >= barStart && x <= barEnd && barEnd > barStart {
			ratio := float64(x-barStart) / float64(barEnd-barStart)
			targetMs := int64(ratio * float64(m.durationMs))
			_ = m.backend.Seek(m.ctx, targetMs)
			m.posMs = targetMs
		}
	}
	return m, nil
}
