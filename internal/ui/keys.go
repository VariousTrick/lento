package ui

import (
	"fmt"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"

	"lento/internal/lyrics"
	"lento/internal/player"
	"lento/internal/spotify"
)

func (m Model) handleKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	if m.searching {
		return m.handleSearchKey(msg)
	}
	if m.filtering {
		return m.handleFilterKey(msg)
	}
	if m.settingEditing {
		return m.handleSettingNumberKey(msg)
	}

	key := msg.String()
	if len(m.artistPicker) > 0 {
		return m.handleArtistPickerKey(key)
	}
	if m.focus == focusMain && m.view == viewSettings && m.settingCursor >= 6 && m.settingCursor <= 8 && len(key) == 1 && key[0] >= '0' && key[0] <= '9' {
		m.settingEditing = true
		m.settingInput = key
		return m, nil
	}
	if m.showHelp {
		if key == "?" || key == "esc" || key == "q" {
			m.showHelp = false
			return m, m.scheduleGraphicRedraw()
		}
		return m, nil
	}
	if key == "?" {
		m.showHelp = true
		if m.coverProto == ProtoKitty {
			clearKittyCover()
		}
		return m, nil
	}

	// Ctrl+F 永远触发全网搜索；/ 用于当前列表内本地过滤。
	if key == m.cfg.Keys.Search || key == "ctrl+f" {
		m.pushHistory()
		m.searching = true
		m.searchInput.Focus()
		m.view = viewSearch
		m.cleanupLeftoverKittyLayers(viewSearch)
		return m, tea.Batch(textinput.Blink, m.scheduleGraphicRedraw())
	}
	if key == "/" {
		if m.focus == focusLibrary || m.view == viewPlaylist || m.view == viewSearch || m.view == viewQueue {
			m.filtering = true
			m.filterInput.Focus()
			if m.focus == focusMain && m.view == viewPlaylist && len(m.tracks) < m.listTotal && !m.loadingMore && m.contextURI != "" {
				m.loadingMore = true
				return m, tea.Batch(textinput.Blink, m.cmdLoadCollection(m.listTitle, m.contextURI, m.listKind, len(m.tracks)))
			}
			return m, textinput.Blink
		}
		return m, nil
	}
	if key == m.cfg.Keys.Quit || key == "ctrl+c" {
		if m.coverProto == ProtoKitty {
			clearKittyCover()
		}
		m.CloseBackend()
		return m, tea.Quit
	}
	if key == "esc" || key == "backspace" {
		if m.filterInput.Value() != "" {
			m.clearListFilter()
			m.syncAllScrolls()
			return m, nil
		}
		if m.popHistory() {
			return m, m.scheduleGraphicRedraw()
		}
		return m, nil
	}
	if key == m.cfg.Keys.PlayPause {
		return m, m.cmdBackendExec(func(b player.Backend) error { return b.PlayPause(m.ctx) })
	}
	if key == m.cfg.Keys.Next {
		return m, m.cmdBackendExec(func(b player.Backend) error { return b.Next(m.ctx) })
	}
	if key == m.cfg.Keys.Prev {
		return m, m.cmdBackendExec(func(b player.Backend) error { return b.Prev(m.ctx) })
	}
	if key == m.cfg.Keys.ToggleLeft {
		m.hideLeft = !m.hideLeft
		return m, m.scheduleGraphicRedraw()
	}
	if key == m.cfg.Keys.ToggleRight {
		m.hideRight = !m.hideRight
		if m.hideRight && m.coverProto == ProtoKitty {
			deleteKittyCoverByID(1)
		}
		return m, m.scheduleGraphicRedraw()
	}

	switch key {
	case "1":
		m.switchMainView(viewHome)
		return m, m.scheduleGraphicRedraw()
	case "2":
		m.switchMainView(viewQueue)
		return m, tea.Batch(m.cmdLoadQueue(), m.scheduleGraphicRedraw())
	case "3":
		m.switchMainView(viewLyrics)
		return m, tea.Batch(m.ensureLyricsLoaded(), m.ensureArtistBgLoaded(), m.scheduleGraphicRedraw())
	case "4":
		m.switchMainView(viewSettings)
		return m, m.scheduleGraphicRedraw()
	case "L":
		if m.view == viewLyrics {
			m.popHistory()
			return m, m.scheduleGraphicRedraw()
		}
		m.switchMainView(viewLyrics)
		return m, tea.Batch(m.ensureLyricsLoaded(), m.ensureArtistBgLoaded(), m.scheduleGraphicRedraw())
	case "tab":
		if m.focus == focusLibrary {
			m.focus = focusMain
		} else {
			m.focus = focusLibrary
		}
		return m, nil
	case "s":
		m.shuffle = !m.shuffle
		m.cfg.Playback.Shuffle = m.shuffle
		_ = m.cfg.Save()
		if m.backend != nil {
			enabled := m.shuffle
			if m.nowURI != "" {
				m.shuffleSynced = true
				return m, m.cmdApplyShuffle(enabled)
			}
			return m, m.cmdBackendExec(func(b player.Backend) error { return b.SetShuffle(m.ctx, enabled) })
		}
		return m, nil
	case "r":
		m.repeatMode = (m.repeatMode + 1) % 3
		m.cfg.Playback.RepeatMode = m.repeatMode
		_ = m.cfg.Save()
		if m.backend != nil {
			mode := m.repeatMode
			return m, m.cmdBackendExec(func(b player.Backend) error {
				applyRepeatMode(m.ctx, b, mode)
				return nil
			})
		}
		return m, nil
	case "a":
		return m.handleAddToQueue()
	case "e":
		return m.handleOpenTrackArtist(false)
	case "E":
		return m.handleOpenTrackArtist(true)
	case "A":
		return m.handleOpenTrackAlbum()
	case "-":
		m.volume = maxInt(0, m.volume-5)
		m.cfg.Playback.Volume = m.volume
		_ = m.cfg.Save()
		vol := m.volume
		return m, m.cmdBackendExec(func(b player.Backend) error { return b.SetVolume(m.ctx, vol) })
	case "=", "+":
		m.volume = minInt(100, m.volume+5)
		m.cfg.Playback.Volume = m.volume
		_ = m.cfg.Save()
		vol := m.volume
		return m, m.cmdBackendExec(func(b player.Backend) error { return b.SetVolume(m.ctx, vol) })
	case "f":
		if m.focus == focusLibrary {
			m.libFilter = (m.libFilter + 1) % 3
			m.libCursor = 0
			m.libTop = 0
			return m, nil
		}
		return m.handleToggleLike()
	case "t":
		m.cfg.ShowTrackLiked = !m.cfg.ShowTrackLiked
		_ = m.cfg.Save()
		if m.cfg.ShowTrackLiked {
			m.toast = m.msg.TrackLikedOnToast
			m.toastUntil = time.Now().Add(3 * time.Second)
			cmds := []tea.Cmd{}
			if idxCmd := m.ensureLikedIndexLoaded(); idxCmd != nil {
				cmds = append(cmds, idxCmd)
			}
			if m.listKind != spotify.KindLiked && len(m.tracks) > 0 {
				cmds = append(cmds, m.cmdCheckTracksLiked(m.tracks))
			}
			if tc := m.ensureTick(); tc != nil {
				cmds = append(cmds, tc)
			}
			return m, tea.Batch(cmds...)
		} else {
			m.toast = m.msg.TrackLikedOffToast
			m.toastUntil = time.Now().Add(3 * time.Second)
			return m, m.ensureTick()
		}
	case "j", "down":
		m.moveCursor(1)
		return m, tea.Batch(m.maybeLoadMoreTracks(), m.redrawIfHome())
	case "k", "up":
		m.moveCursor(-1)
		return m, m.redrawIfHome()
	case "pgdown":
		m.moveCursor(m.listViewportRows())
		return m, tea.Batch(m.maybeLoadMoreTracks(), m.redrawIfHome())
	case "pgup":
		m.moveCursor(-m.listViewportRows())
		return m, m.redrawIfHome()
	case "home", "g":
		m.moveCursor(-100000)
		return m, m.redrawIfHome()
	case "end", "G":
		m.moveCursor(100000)
		return m, tea.Batch(m.maybeLoadMoreTracks(), m.redrawIfHome())
	case "h", "left":
		if m.focus == focusMain && m.view == viewSettings {
			return m, m.cycleSetting(-1)
		}
		if m.focus == focusMain && m.view == viewHome {
			m.jumpHomeSection(-1)
			return m, m.redrawIfHome()
		}
		return m, nil
	case "l", "right":
		if m.focus == focusMain && m.view == viewSettings {
			return m, m.cycleSetting(1)
		}
		if m.focus == focusMain && m.view == viewHome {
			m.jumpHomeSection(1)
			return m, m.redrawIfHome()
		}
		return m, nil
	case "enter":
		return m.handleEnter()
	}
	return m, nil
}

func (m Model) handleSearchKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "esc":
		m.searching = false
		m.searchInput.Blur()
		m.popHistory()
		return m, m.scheduleGraphicRedraw()
	case "enter":
		q := strings.TrimSpace(m.searchInput.Value())
		m.searching = false
		m.searchInput.Blur()
		if q == "" {
			return m, nil
		}
		m.loading = true
		m.listTitle = q
		return m, m.cmdSearch(q)
	}
	var cmd tea.Cmd
	m.searchInput, cmd = m.searchInput.Update(msg)
	return m, cmd
}

func (m Model) handleFilterKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "esc":
		m.clearListFilter()
		m.syncAllScrolls()
		return m, nil
	case "enter":
		m.filtering = false
		m.filterInput.Blur()
		return m, nil
	}
	var cmd tea.Cmd
	m.filterInput, cmd = m.filterInput.Update(msg)
	m.libCursor = 0
	m.libTop = 0
	m.trackCursor = 0
	m.trackTop = 0
	m.queueCursor = 0
	m.queueTop = 0
	return m, cmd
}

func (m *Model) clearListFilter() {
	m.filtering = false
	m.filterInput.Blur()
	m.filterInput.SetValue("")
}

func (m *Model) switchMainView(v mainView) {
	if m.view != v {
		m.pushHistory()
	}
	m.clearListFilter()
	m.view = v
	m.focus = focusMain
	m.cleanupLeftoverKittyLayers(v)
}

func (m *Model) pushHistory() {
	snap := navSnapshot{
		view:        m.view,
		focus:       m.focus,
		listTitle:   m.listTitle,
		contextURI:  m.contextURI,
		listKind:    m.listKind,
		tracks:      m.tracks,
		listTotal:   m.listTotal,
		trackCursor: m.trackCursor,
		trackTop:    m.trackTop,
		homeCursor:  m.homeCursor,
	}
	m.history = append(m.history, snap)
	if len(m.history) > 20 {
		m.history = m.history[1:]
	}
}

func (m *Model) popHistory() bool {
	if len(m.history) == 0 {
		return false
	}
	snap := m.history[len(m.history)-1]
	m.history = m.history[:len(m.history)-1]
	m.clearListFilter()
	m.view = snap.view
	m.focus = snap.focus
	m.listTitle = snap.listTitle
	m.contextURI = snap.contextURI
	m.listKind = snap.listKind
	m.tracks = snap.tracks
	m.listTotal = snap.listTotal
	m.trackCursor = snap.trackCursor
	m.trackTop = snap.trackTop
	m.homeCursor = snap.homeCursor
	m.cleanupLeftoverKittyLayers(snap.view)
	return true
}

func (m *Model) moveCursor(delta int) {
	maxRows := maxInt(1, m.listViewportRows())
	if m.focus == focusLibrary {
		items := m.filteredLibrary()
		if len(items) == 0 {
			return
		}
		m.libCursor = clamp(m.libCursor+delta, 0, len(items)-1)
		m.libTop = adjustScroll(m.libCursor, m.libTop, maxRows, len(items))
		return
	}

	switch m.view {
	case viewHome:
		if len(m.homeCards) > 0 {
			m.homeCursor = clamp(m.homeCursor+delta, 0, len(m.homeCards)-1)
		}
	case viewPlaylist, viewSearch:
		tracks := m.filteredTracks()
		if len(tracks) > 0 {
			m.trackCursor = clamp(m.trackCursor+delta, 0, len(tracks)-1)
			m.trackTop = adjustScroll(m.trackCursor, m.trackTop, maxRows, len(tracks))
		}
	case viewArtist:
		if m.artistDetail != nil {
			total := len(m.artistDetail.TopTracks) + len(m.artistDetail.Albums)
			if total > 0 {
				m.artistCursor = clamp(m.artistCursor+delta, 0, total-1)
				m.artistTop = adjustScroll(m.artistCursor, m.artistTop, maxRows, total)
			}
		}
	case viewQueue:
		queue := m.filteredQueue()
		if len(queue) > 0 {
			m.queueCursor = clamp(m.queueCursor+delta, 0, len(queue)-1)
			m.queueTop = adjustScroll(m.queueCursor, m.queueTop, maxRows, len(queue))
		}
	case viewSettings:
		m.settingCursor = clamp(m.settingCursor+delta, 0, settingsItemCount-1)
	case viewLyrics:
		if len(m.lyricsLines) > 0 {
			cur := m.lyricsCursor
			if cur < 0 {
				cur = maxInt(0, lyrics.ActiveIndex(m.lyricsLines, m.posMs))
			}
			m.lyricsCursor = clamp(cur+delta, 0, len(m.lyricsLines)-1)
		}
	}
}

func (m *Model) syncAllScrolls() {
	maxRows := maxInt(1, m.listViewportRows())
	m.libTop = adjustScroll(m.libCursor, m.libTop, maxRows, len(m.filteredLibrary()))
	m.trackTop = adjustScroll(m.trackCursor, m.trackTop, maxRows, len(m.filteredTracks()))
	m.queueTop = adjustScroll(m.queueCursor, m.queueTop, maxRows, len(m.filteredQueue()))
}

func (m Model) listViewportRows() int {
	return maxInt(1, m.height-14)
}

func adjustScroll(cursor, top, maxRows, total int) int {
	if total <= maxRows {
		return 0
	}
	if cursor < top {
		top = cursor
	}
	if cursor >= top+maxRows {
		top = cursor - maxRows + 1
	}
	return clamp(top, 0, total-maxRows)
}

func (m Model) handleEnter() (tea.Model, tea.Cmd) {
	if m.focus == focusLibrary {
		items := m.filteredLibrary()
		if m.libCursor < 0 || m.libCursor >= len(items) {
			return m, nil
		}
		target := items[m.libCursor]
		m.loading = true
		return m, m.cmdLoadCollection(target.Name, target.URI, target.Kind, 0)
	}

	switch m.view {
	case viewHome:
		if m.homeCursor < 0 || m.homeCursor >= len(m.homeCards) {
			return m, nil
		}
		card := m.homeCards[m.homeCursor]
		m.loading = true
		return m, m.cmdLoadCollection(card.Title, card.URI, card.Kind, 0)

	case viewSettings:
		if m.settingCursor >= 6 && m.settingCursor <= 8 {
			m.settingEditing = true
			m.settingInput = ""
			return m, nil
		}
		return m, m.cycleSetting(1)

	case viewQueue:
		queue := m.filteredQueue()
		if m.queueCursor >= 0 && m.queueCursor < len(queue) && m.backend != nil {
			uri := queue[m.queueCursor].URI
			return m, m.cmdBackendExec(func(b player.Backend) error { return b.SkipTo(m.ctx, uri) })
		}
		return m, nil

	case viewLyrics:
		if len(m.lyricsLines) > 0 && m.backend != nil {
			idx := m.lyricsCursor
			if idx < 0 {
				idx = maxInt(0, lyrics.ActiveIndex(m.lyricsLines, m.posMs))
			}
			idx = clamp(idx, 0, len(m.lyricsLines)-1)
			targetMs := m.lyricsLines[idx].StartMs
			m.lyricsCursor = -1
			m.posMs = targetMs
			m.lastSyncAt = time.Now()
			if m.mprisSrv != nil {
				m.mprisSrv.EmitSeeked(targetMs * 1000)
			}
			return m, tea.Batch(
				m.cmdBackendExec(func(b player.Backend) error { return b.Seek(m.ctx, targetMs) }),
				m.scheduleGraphicRedraw(),
			)
		}
		return m, nil

	case viewPlaylist, viewSearch:
		tracks := m.filteredTracks()
		if len(tracks) == 0 || m.backend == nil || m.trackCursor >= len(tracks) {
			return m, nil
		}
		tr := tracks[m.trackCursor]
		ctxURI := m.contextURI
		offsetURI := tr.URI
		if ctxURI == "spotify:liked" {
			if uname := m.tokenMgr.CachedUsername(); uname != "" {
				ctxURI = fmt.Sprintf("spotify:user:%s:collection", uname)
			} else {
				ctxURI = tr.URI
				offsetURI = ""
			}
		} else if ctxURI == "" {
			ctxURI = tr.URI
			offsetURI = ""
		}
		return m, m.cmdBackendExec(func(b player.Backend) error { return b.PlayContext(m.ctx, ctxURI, offsetURI) })

	case viewArtist:
		if m.artistDetail == nil {
			return m, nil
		}
		topLen := len(m.artistDetail.TopTracks)
		if m.artistCursor < topLen {
			if m.backend != nil {
				tr := m.artistDetail.TopTracks[m.artistCursor]
				return m, m.cmdBackendExec(func(b player.Backend) error { return b.PlayContext(m.ctx, tr.URI, "") })
			}
			return m, nil
		}
		albIdx := m.artistCursor - topLen
		if albIdx >= 0 && albIdx < len(m.artistDetail.Albums) {
			alb := m.artistDetail.Albums[albIdx]
			m.loading = true
			return m, m.cmdLoadCollection(alb.Name, alb.URI, spotify.KindAlbum, 0)
		}
	}
	return m, nil
}

func (m *Model) maybeLoadMoreTracks() tea.Cmd {
	if m.view != viewPlaylist || m.loadingMore || m.loading || m.filterInput.Value() != "" {
		return nil
	}
	if len(m.tracks) == 0 || (m.listTotal > 0 && len(m.tracks) >= m.listTotal) {
		return nil
	}
	if m.trackCursor < len(m.tracks)-15 {
		return nil
	}
	m.loadingMore = true
	return m.cmdLoadCollection(m.listTitle, m.contextURI, m.listKind, len(m.tracks))
}

func (m Model) handleArtistPickerKey(key string) (tea.Model, tea.Cmd) {
	switch key {
	case "esc", "q":
		m.artistPicker = nil
		return m, m.scheduleGraphicRedraw()
	case "j", "down":
		m.pickerCursor = clamp(m.pickerCursor+1, 0, len(m.artistPicker)-1)
	case "k", "up":
		m.pickerCursor = clamp(m.pickerCursor-1, 0, len(m.artistPicker)-1)
	case "enter":
		if m.pickerCursor >= 0 && m.pickerCursor < len(m.artistPicker) {
			chosen := m.artistPicker[m.pickerCursor]
			m.artistPicker = nil
			m.loading = true
			return m, m.cmdLoadArtistByURI(chosen.URI, "")
		}
	}
	return m, nil
}
