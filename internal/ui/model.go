package ui

import (
	"context"
	"fmt"
	"image"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"

	"lento/internal/auth"
	"lento/internal/config"
	"lento/internal/i18n"
	"lento/internal/player"
	"lento/internal/spotify"
)

type focusArea int

const (
	focusLibrary focusArea = iota
	focusMain
)

type mainView int

const (
	viewHome mainView = iota
	viewPlaylist
	viewSearch
	viewQueue
	viewSettings
)

type libFilter int

const (
	filterAll libFilter = iota
	filterPlaylist
	filterAlbum
)

type navSnapshot struct {
	view        mainView
	focus       focusArea
	listTitle   string
	contextURI  string
	listKind    spotify.LibraryKind
	tracks      []spotify.Track
	listTotal   int
	trackCursor int
	trackTop    int
	homeCursor  int
}

// Model 为 lento 主界面 Bubble Tea 状态模型。
type Model struct {
	ctx      context.Context
	cfg      *config.Config
	tokenMgr *auth.Manager
	data     *spotify.Client
	backend  player.Backend
	events   <-chan player.Event
	msg      i18n.Messages
	styles   themeStyles

	width  int
	height int

	focus     focusArea
	view      mainView
	libFilter libFilter
	hideLeft  bool
	hideRight bool
	history   []navSnapshot

	searching   bool
	searchInput textinput.Model

	filtering   bool
	filterInput textinput.Model

	// 左栏音乐库状态与视口偏移
	libAll    []spotify.LibraryItem
	libCursor int
	libTop    int

	// 主页卡片状态
	homeSections []spotify.HomeSection
	homeCards    []spotify.HomeCard
	homeCursor   int

	// 曲目列表、分页与视口偏移
	listTitle   string
	contextURI  string
	listKind    spotify.LibraryKind
	tracks      []spotify.Track
	listTotal   int
	loadingMore bool
	trackCursor int
	trackTop    int
	loading     bool
	statusErr   string

	// 待播队列、红心状态（仅用于 f 键切换）与设置页状态
	queue         []player.QueueTrack
	queueCursor   int
	queueTop      int
	likedMap      map[string]bool
	showHelp      bool
	toast         string
	toastUntil    time.Time
	errUntil      time.Time
	settingCursor int
	settingNotice string

	// 播放引擎状态与封面渲染
	backendStarting bool
	nowURI          string
	nowName         string
	nowArtist       string
	nowAlbum        string
	nowAudio        string
	nowCoverURL      string
	nowCoverImg      image.Image
	nowCoverArt      string
	nowMiniCoverArt  string
	coverProto       CoverProtocol
	playing         bool
	shuffle         bool
	repeatMode      int // 0=关闭 1=列表循环 2=单曲循环
	posMs           int64
	durationMs      int64
	lastSyncAt      time.Time
	volume          int
}

type backendReadyMsg struct {
	backend player.Backend
	events  <-chan player.Event
	err     error
}

type libraryLoadedMsg struct {
	items []spotify.LibraryItem
	err   error
}

type homeLoadedMsg struct {
	sections []spotify.HomeSection
	err      error
}

type tracksLoadedMsg struct {
	title      string
	contextURI string
	kind       spotify.LibraryKind
	offset     int
	total      int
	tracks     []spotify.Track
	err        error
}

type searchLoadedMsg struct {
	tracks []spotify.Track
	err    error
}

type queueLoadedMsg struct {
	items []player.QueueTrack
	err   error
}

type playerEventMsg struct {
	ev player.Event
}

type playerClosedMsg struct{}

type coverLoadedMsg struct {
	url string
	img image.Image
}

type localizedTrackMsg struct {
	track spotify.Track
}

type drawGraphicMsg struct{}

type delayedQueueMsg struct{}

type likedCheckedMsg struct {
	states map[string]bool
}

type actionToastMsg struct {
	text         string
	refreshQueue bool
	err          error
}

type tickMsg time.Time

// NewModel 构建主界面模型，立即展示 UI 并在后台异步拉起播放引擎。
func NewModel(
	ctx context.Context,
	cfg *config.Config,
	tokenMgr *auth.Manager,
	data *spotify.Client,
	msg i18n.Messages,
) Model {
	ti := textinput.New()
	ti.Placeholder = msg.SearchPlaceholder
	ti.CharLimit = 80
	ti.Width = 34

	fi := textinput.New()
	fi.Placeholder = msg.FilterPlaceholder
	fi.CharLimit = 60
	fi.Width = 30

	liked := spotify.LibraryItem{
		URI:  "spotify:liked",
		ID:   "liked",
		Kind: spotify.KindLiked,
		Name: msg.LikedSongs,
	}

	return Model{
		ctx:             ctx,
		cfg:             cfg,
		tokenMgr:        tokenMgr,
		data:            data,
		msg:             msg,
		styles:          newThemeStyles(),
		focus:           focusMain,
		view:            viewHome,
		coverProto:      resolveCoverProtocol(cfg.CoverMode),
		searchInput:     ti,
		filterInput:     fi,
		libAll:          []spotify.LibraryItem{liked},
		likedMap:        make(map[string]bool),
		loading:         true,
		backendStarting: true,
		shuffle:         cfg.Playback.Shuffle,
		repeatMode:      cfg.Playback.RepeatMode,
		volume:          cfg.Playback.Volume,
	}
}

// CloseBackend 回收后台受管播放子进程。
func (m *Model) CloseBackend() {
	if m.backend != nil {
		_ = m.backend.Close()
		m.backend = nil
	}
}

func (m Model) Init() tea.Cmd {
	return tea.Batch(
		m.cmdStartBackend(),
		m.cmdLoadLibrary(),
		m.cmdLoadHome(),
		m.cmdTick(),
	)
}

func (m Model) Update(rawMsg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := rawMsg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		m.syncAllScrolls()
		m.refreshCoverRender()
		return m, m.scheduleGraphicRedraw()

	case backendReadyMsg:
		m.backendStarting = false
		if msg.err != nil {
			m.statusErr = msg.err.Error()
			return m, nil
		}
		m.backend = msg.backend
		m.events = msg.events
		return m, tea.Batch(m.cmdSyncSavedPlaybackState(), m.cmdNextPlayerEvent(), m.cmdLoadQueue())

	case tickMsg:
		if m.toast != "" && time.Now().After(m.toastUntil) {
			m.toast = ""
		}
		if m.statusErr != "" && !m.errUntil.IsZero() && time.Now().After(m.errUntil) {
			m.statusErr = ""
		}
		if m.playing && !m.lastSyncAt.IsZero() && m.durationMs > 0 {
			elapsed := time.Since(m.lastSyncAt).Milliseconds()
			if m.posMs+elapsed <= m.durationMs {
				m.posMs += elapsed
			} else {
				m.posMs = m.durationMs
			}
			m.lastSyncAt = time.Time(msg)
		}
		return m, m.cmdTick()

	case libraryLoadedMsg:
		if msg.err != nil {
			m.statusErr = msg.err.Error()
			return m, nil
		}
		liked := spotify.LibraryItem{
			URI:  "spotify:liked",
			ID:   "liked",
			Kind: spotify.KindLiked,
			Name: m.msg.LikedSongs,
		}
		m.libAll = append([]spotify.LibraryItem{liked}, msg.items...)
		return m, nil

	case homeLoadedMsg:
		m.loading = false
		if msg.err != nil {
			m.statusErr = msg.err.Error()
			return m, nil
		}
		m.homeSections = msg.sections
		m.homeCards = m.homeCards[:0]
		for _, sec := range msg.sections {
			m.homeCards = append(m.homeCards, sec.Cards...)
		}
		m.homeCursor = 0
		return m, m.scheduleGraphicRedraw()

	case tracksLoadedMsg:
		m.loading = false
		m.loadingMore = false
		if msg.err != nil {
			m.statusErr = msg.err.Error()
			return m, nil
		}
		if msg.kind == spotify.KindLiked {
			for _, tr := range msg.tracks {
				m.likedMap[tr.URI] = true
			}
		}
		if msg.offset == 0 {
			m.pushHistory()
			m.clearListFilter()
			m.listTitle = msg.title
			m.contextURI = msg.contextURI
			m.listKind = msg.kind
			m.tracks = msg.tracks
			m.listTotal = msg.total
			m.trackCursor = 0
			m.trackTop = 0
			m.view = viewPlaylist
			m.focus = focusMain
			if msg.kind == spotify.KindLiked {
				return m, m.scheduleGraphicRedraw()
			}
			return m, tea.Batch(m.cmdCheckTracksLiked(msg.tracks), m.scheduleGraphicRedraw())
		}
		m.tracks = append(m.tracks, msg.tracks...)
		m.listTotal = msg.total
		if msg.kind == spotify.KindLiked {
			return m, nil
		}
		return m, m.cmdCheckTracksLiked(msg.tracks)

	case searchLoadedMsg:
		m.loading = false
		if msg.err != nil {
			m.statusErr = msg.err.Error()
			return m, nil
		}
		m.clearListFilter()
		m.tracks = msg.tracks
		m.listTotal = len(msg.tracks)
		m.trackCursor = 0
		m.trackTop = 0
		m.contextURI = ""
		m.view = viewSearch
		m.focus = focusMain
		return m, tea.Batch(m.cmdCheckTracksLiked(msg.tracks), m.scheduleGraphicRedraw())

	case queueLoadedMsg:
		if msg.err == nil {
			m.queue = msg.items
		}
		return m, nil

	case delayedQueueMsg:
		return m, m.cmdLoadQueue()

	case likedCheckedMsg:
		for u, saved := range msg.states {
			m.likedMap[u] = saved
		}
		return m, nil

	case actionToastMsg:
		if msg.err != nil {
			m.statusErr = msg.err.Error()
			m.errUntil = time.Now().Add(5 * time.Second)
			return m, nil
		}
		m.toast = msg.text
		m.toastUntil = time.Now().Add(3 * time.Second)
		if msg.refreshQueue {
			return m, m.cmdLoadQueue()
		}
		return m, nil

	case localizedTrackMsg:
		if msg.track.URI == m.nowURI {
			m.nowName = msg.track.Name
			if msg.track.Artist != "" {
				m.nowArtist = msg.track.Artist
			}
			if msg.track.Album != "" {
				m.nowAlbum = msg.track.Album
			}
		}
		return m, nil

	case coverLoadedMsg:
		if msg.url == m.nowCoverURL {
			m.nowCoverImg = msg.img
			m.refreshCoverRender()
			return m, m.scheduleGraphicRedraw()
		}
		return m, nil

	case drawGraphicMsg:
		m.drawCoverGraphicIfVisible()
		return m, nil

	case playerEventMsg:
		cmd := m.applyPlayerEvent(msg.ev)
		return m, tea.Batch(cmd, m.cmdNextPlayerEvent())

	case playerClosedMsg:
		return m, nil

	case tea.KeyMsg:
		return m.handleKey(msg)
	}
	return m, nil
}

func (m Model) handleKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	if m.searching {
		return m.handleSearchKey(msg)
	}
	if m.filtering {
		return m.handleFilterKey(msg)
	}

	key := msg.String()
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
		return m, textinput.Blink
	}
	if key == "/" {
		if m.focus == focusLibrary || m.view == viewPlaylist || m.view == viewSearch || m.view == viewQueue {
			m.filtering = true
			m.filterInput.Focus()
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
		if m.backend != nil {
			_ = m.backend.PlayPause(m.ctx)
		}
		return m, nil
	}
	if key == m.cfg.Keys.Next {
		if m.backend != nil {
			_ = m.backend.Next(m.ctx)
		}
		return m, nil
	}
	if key == m.cfg.Keys.Prev {
		if m.backend != nil {
			_ = m.backend.Prev(m.ctx)
		}
		return m, nil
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
		return m, m.cmdLoadQueue()
	case "3":
		m.switchMainView(viewSettings)
		return m, nil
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
			_ = m.backend.SetShuffle(m.ctx, m.shuffle)
		}
		return m, nil
	case "r":
		m.repeatMode = (m.repeatMode + 1) % 3
		m.cfg.Playback.RepeatMode = m.repeatMode
		_ = m.cfg.Save()
		if m.backend != nil {
			m.applyRepeatModeToBackend()
		}
		return m, nil
	case "a":
		return m.handleAddToQueue()
	case "-":
		m.volume = maxInt(0, m.volume-5)
		m.cfg.Playback.Volume = m.volume
		_ = m.cfg.Save()
		if m.backend != nil {
			_ = m.backend.SetVolume(m.ctx, m.volume)
		}
		return m, nil
	case "=", "+":
		m.volume = minInt(100, m.volume+5)
		m.cfg.Playback.Volume = m.volume
		_ = m.cfg.Save()
		if m.backend != nil {
			_ = m.backend.SetVolume(m.ctx, m.volume)
		}
		return m, nil
	case "f":
		if m.focus == focusLibrary {
			m.libFilter = (m.libFilter + 1) % 3
			m.libCursor = 0
			m.libTop = 0
			return m, nil
		}
		return m.handleToggleLike()
	case "j", "down":
		m.moveCursor(1)
		return m, m.maybeLoadMoreTracks()
	case "k", "up":
		m.moveCursor(-1)
		return m, nil
	case "pgdown":
		m.moveCursor(m.listViewportRows())
		return m, m.maybeLoadMoreTracks()
	case "pgup":
		m.moveCursor(-m.listViewportRows())
		return m, nil
	case "home", "g":
		m.moveCursor(-100000)
		return m, nil
	case "end", "G":
		m.moveCursor(100000)
		return m, m.maybeLoadMoreTracks()
	case "h", "left":
		if m.focus == focusMain && m.view == viewSettings {
			return m, m.cycleSetting(-1)
		}
		if m.focus == focusMain && m.view == viewHome {
			m.moveCursor(-1)
		}
		return m, nil
	case "l", "right":
		if m.focus == focusMain && m.view == viewSettings {
			return m, m.cycleSetting(1)
		}
		if m.focus == focusMain && m.view == viewHome {
			m.moveCursor(1)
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
	case viewQueue:
		queue := m.filteredQueue()
		if len(queue) > 0 {
			m.queueCursor = clamp(m.queueCursor+delta, 0, len(queue)-1)
			m.queueTop = adjustScroll(m.queueCursor, m.queueTop, maxRows, len(queue))
		}
	case viewSettings:
		m.settingCursor = clamp(m.settingCursor+delta, 0, settingsItemCount-1)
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
		return m, m.cycleSetting(1)

	case viewQueue:
		queue := m.filteredQueue()
		if m.queueCursor >= 0 && m.queueCursor < len(queue) && m.backend != nil {
			if err := m.backend.SkipTo(m.ctx, queue[m.queueCursor].URI); err != nil {
				m.statusErr = err.Error()
				m.errUntil = time.Now().Add(5 * time.Second)
			}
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
		if err := m.backend.PlayContext(m.ctx, ctxURI, offsetURI); err != nil {
			m.statusErr = err.Error()
			m.errUntil = time.Now().Add(5 * time.Second)
		} else {
			m.statusErr = ""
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

func (m *Model) applyPlayerEvent(ev player.Event) tea.Cmd {
	switch ev.Type {
	case player.EventMetadata:
		m.nowURI = ev.TrackURI
		m.nowName = ev.TrackName
		m.nowArtist = ev.Artist
		m.nowAlbum = ev.Album
		m.nowAudio = ev.AudioInfo
		m.posMs = ev.PositionMs
		m.durationMs = ev.DurationMs
		m.lastSyncAt = time.Now()
		cmds := []tea.Cmd{
			m.cmdLoadQueue(),
			m.cmdDelayedQueueLoad(),
			m.cmdFetchLocalizedTrack(ev.TrackURI),
			m.cmdCheckSingleLiked(ev.TrackURI),
		}
		if ev.AlbumCoverURL != "" && ev.AlbumCoverURL != m.nowCoverURL {
			m.nowCoverURL = ev.AlbumCoverURL
			m.nowCoverImg = nil
			m.nowCoverArt = ""
			cmds = append(cmds, m.cmdFetchCover(ev.AlbumCoverURL))
		}
		return tea.Batch(cmds...)
	case player.EventQueue:
		return m.cmdLoadQueue()
	case player.EventPlaying:
		m.playing = true
		m.lastSyncAt = time.Now()
		return tea.Batch(m.cmdLoadQueue(), m.cmdDelayedQueueLoad())
	case player.EventPaused:
		m.playing = false
	case player.EventStopped:
		m.playing = false
		m.posMs = 0
	case player.EventSeek:
		m.posMs = ev.PositionMs
		m.durationMs = ev.DurationMs
		m.lastSyncAt = time.Now()
	case player.EventVolume:
		m.volume = ev.Volume
	case player.EventShuffle:
		m.shuffle = ev.Shuffle
	case player.EventRepeatContext:
		if ev.Repeat {
			m.repeatMode = 1
		} else if m.repeatMode == 1 {
			m.repeatMode = 0
		}
	case player.EventRepeatTrack:
		if ev.Repeat {
			m.repeatMode = 2
		} else if m.repeatMode == 2 {
			m.repeatMode = 0
		}
	case player.EventError:
		m.statusErr = ev.Message
		m.errUntil = time.Now().Add(5 * time.Second)
	}
	return nil
}

func (m Model) applyRepeatModeToBackend() {
	if m.backend == nil {
		return
	}
	switch m.repeatMode {
	case 0:
		_ = m.backend.SetRepeat(m.ctx, false)
		_ = m.backend.SetRepeatTrack(m.ctx, false)
	case 1:
		_ = m.backend.SetRepeatTrack(m.ctx, false)
		_ = m.backend.SetRepeat(m.ctx, true)
	case 2:
		_ = m.backend.SetRepeat(m.ctx, false)
		_ = m.backend.SetRepeatTrack(m.ctx, true)
	}
}

func (m *Model) refreshCoverRender() {
	if m.nowCoverImg == nil {
		m.nowCoverArt = ""
		m.nowMiniCoverArt = ""
		return
	}
	if m.coverProto == ProtoHalfBlock {
		m.nowCoverArt = encodeHalfBlock(m.nowCoverImg, 24, 12)
		m.nowMiniCoverArt = encodeHalfBlock(m.nowCoverImg, 8, 4)
		return
	}
	m.nowCoverArt = emptyPlaceholder(24, 12)
	m.nowMiniCoverArt = emptyPlaceholder(8, 4)
}

func (m Model) drawCoverGraphicIfVisible() {
	if m.nowCoverImg == nil || m.showHelp || m.coverProto == ProtoHalfBlock {
		return
	}

	// 1. 右栏大封面（imageID=1）
	if !m.hideRight && m.width >= 120 {
		col := m.width - 27
		row := 7
		if col >= 1 {
			if m.coverProto == ProtoKitty {
				drawKittyCover(m.nowCoverImg, 1, row, col, 24, 12)
			} else if m.coverProto == ProtoSixel {
				drawSixelCover(m.nowCoverImg, row, col, 24, 12)
			}
		}
	}

	// 2. 底栏左侧小封面（imageID=2）
	if m.width >= 60 && m.height >= 10 {
		miniRow := m.height - 4
		miniCol := 3
		if m.coverProto == ProtoKitty {
			drawKittyCover(m.nowCoverImg, 2, miniRow, miniCol, 8, 4)
		} else if m.coverProto == ProtoSixel {
			drawSixelCover(m.nowCoverImg, miniRow, miniCol, 8, 4)
		}
	}
}

func (m Model) scheduleGraphicRedraw() tea.Cmd {
	if m.coverProto == ProtoHalfBlock || m.nowCoverImg == nil {
		return nil
	}
	return tea.Tick(30*time.Millisecond, func(time.Time) tea.Msg {
		return drawGraphicMsg{}
	})
}

func (m Model) filteredLibrary() []spotify.LibraryItem {
	kw := strings.ToLower(strings.TrimSpace(m.filterInput.Value()))
	useFilter := m.focus == focusLibrary && kw != ""

	out := make([]spotify.LibraryItem, 0, len(m.libAll))
	for _, it := range m.libAll {
		if m.libFilter == filterPlaylist && it.Kind != spotify.KindPlaylist && it.Kind != spotify.KindLiked {
			continue
		}
		if m.libFilter == filterAlbum && it.Kind != spotify.KindAlbum {
			continue
		}
		if useFilter && !strings.Contains(strings.ToLower(it.Name+" "+it.Subtitle), kw) {
			continue
		}
		out = append(out, it)
	}
	return out
}

func (m Model) filteredTracks() []spotify.Track {
	kw := strings.ToLower(strings.TrimSpace(m.filterInput.Value()))
	if kw == "" || m.focus == focusLibrary {
		return m.tracks
	}
	out := make([]spotify.Track, 0, len(m.tracks))
	for _, tr := range m.tracks {
		if strings.Contains(strings.ToLower(tr.Name+" "+tr.Artist+" "+tr.Album), kw) {
			out = append(out, tr)
		}
	}
	return out
}

func (m Model) filteredQueue() []player.QueueTrack {
	kw := strings.ToLower(strings.TrimSpace(m.filterInput.Value()))
	if kw == "" || m.focus == focusLibrary {
		return m.queue
	}
	out := make([]player.QueueTrack, 0, len(m.queue))
	for _, q := range m.queue {
		if strings.Contains(strings.ToLower(q.Name+" "+q.Artist+" "+q.Album), kw) {
			out = append(out, q)
		}
	}
	return out
}

func (m Model) cmdStartBackend() tea.Cmd {
	return func() tea.Msg {
		token, err := m.tokenMgr.GetAccessToken(m.ctx)
		if err != nil {
			return backendReadyMsg{err: err}
		}

		username := m.tokenMgr.CachedUsername()
		if username == "" {
			prof, err := m.data.GetProfile(m.ctx)
			if err != nil {
				return backendReadyMsg{err: err}
			}
			username = prof.Username
			m.tokenMgr.SaveProfile(prof.Username, prof.Name)
		}

		logFile, _ := os.OpenFile(filepath.Join(m.cfg.CacheDir, "go-librespot.log"), os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
		backend, err := player.StartGoLibrespot(m.ctx, player.GoLibrespotOptions{
			RuntimeDir:   m.cfg.CacheDir,
			DeviceName:   m.cfg.DeviceName,
			AudioBackend: m.cfg.AudioBackend,
			Bitrate:      m.cfg.Bitrate,
			Username:     username,
			AccessToken:  token,
			LogWriter:    logFile,
		})
		if err != nil {
			return backendReadyMsg{err: err}
		}

		events, err := backend.SubscribeEvents(m.ctx)
		if err != nil {
			_ = backend.Close()
			return backendReadyMsg{err: err}
		}
		return backendReadyMsg{backend: backend, events: events}
	}
}

func (m Model) cmdSyncSavedPlaybackState() tea.Cmd {
	return func() tea.Msg {
		if m.backend == nil {
			return nil
		}
		if m.cfg.Playback.Volume != 100 {
			_ = m.backend.SetVolume(m.ctx, m.cfg.Playback.Volume)
		}
		if m.cfg.Playback.Shuffle {
			_ = m.backend.SetShuffle(m.ctx, true)
		}
		m.applyRepeatModeToBackend()
		return nil
	}
}

func (m Model) cmdLoadLibrary() tea.Cmd {
	return func() tea.Msg {
		playlists, err := m.data.GetLibraryItems(m.ctx, "Playlists", 100)
		if err != nil {
			return libraryLoadedMsg{err: err}
		}
		albums, err := m.data.GetLibraryItems(m.ctx, "Albums", 50)
		if err != nil {
			return libraryLoadedMsg{items: playlists}
		}
		return libraryLoadedMsg{items: append(playlists, albums...)}
	}
}

func (m Model) cmdLoadHome() tea.Cmd {
	return func() tea.Msg {
		sections, err := m.data.GetHomeSections(m.ctx)
		return homeLoadedMsg{sections: sections, err: err}
	}
}

func (m Model) cmdLoadCollection(title, uri string, kind spotify.LibraryKind, offset int) tea.Cmd {
	return func() tea.Msg {
		const pageLimit = 100
		if kind == spotify.KindLiked {
			tracks, total, err := m.data.GetLikedTracks(m.ctx, offset, pageLimit)
			return tracksLoadedMsg{title: title, contextURI: uri, kind: kind, offset: offset, total: total, tracks: tracks, err: err}
		}
		if kind == spotify.KindPlaylist {
			tracks, total, err := m.data.GetPlaylistTracks(m.ctx, uri, offset, pageLimit)
			return tracksLoadedMsg{title: title, contextURI: uri, kind: kind, offset: offset, total: total, tracks: tracks, err: err}
		}
		if kind == spotify.KindAlbum {
			tracks, total, err := m.data.GetAlbumTracks(m.ctx, uri, offset, pageLimit)
			return tracksLoadedMsg{title: title, contextURI: uri, kind: kind, offset: offset, total: total, tracks: tracks, err: err}
		}
		return tracksLoadedMsg{title: title, contextURI: uri, kind: kind, offset: offset}
	}
}

func (m Model) cmdSearch(q string) tea.Cmd {
	return func() tea.Msg {
		tracks, err := m.data.SearchTracks(m.ctx, q, 30)
		return searchLoadedMsg{tracks: tracks, err: err}
	}
}

func (m Model) cmdLoadQueue() tea.Cmd {
	if m.backend == nil {
		return nil
	}
	return func() tea.Msg {
		items, err := m.backend.GetQueue(m.ctx)
		return queueLoadedMsg{items: items, err: err}
	}
}

func (m Model) cmdFetchCover(url string) tea.Cmd {
	return func() tea.Msg {
		img, err := fetchCoverImage(m.ctx, url)
		if err != nil {
			return nil
		}
		return coverLoadedMsg{url: url, img: img}
	}
}

func (m Model) cmdFetchLocalizedTrack(trackURI string) tea.Cmd {
	if !strings.HasPrefix(trackURI, "spotify:track:") {
		return nil
	}
	return func() tea.Msg {
		tr, err := m.data.GetTrack(m.ctx, trackURI)
		if err != nil {
			return nil
		}
		return localizedTrackMsg{track: tr}
	}
}

func (m Model) cmdNextPlayerEvent() tea.Cmd {
	if m.events == nil {
		return nil
	}
	return func() tea.Msg {
		ev, ok := <-m.events
		if !ok {
			return playerClosedMsg{}
		}
		return playerEventMsg{ev: ev}
	}
}

func (m Model) handleToggleLike() (tea.Model, tea.Cmd) {
	targetURI := m.nowURI
	tracks := m.filteredTracks()
	if m.focus == focusMain && (m.view == viewPlaylist || m.view == viewSearch) && len(tracks) > 0 && m.trackCursor < len(tracks) {
		targetURI = tracks[m.trackCursor].URI
	}
	if targetURI == "" {
		return m, nil
	}
	nextLiked := !m.likedMap[targetURI]
	m.likedMap[targetURI] = nextLiked

	toastText := m.msg.LikedToast
	if !nextLiked {
		toastText = m.msg.UnlikedToast
	}
	return m, func() tea.Msg {
		err := m.data.SetLiked(m.ctx, targetURI, nextLiked)
		return actionToastMsg{text: toastText, err: err}
	}
}

func (m Model) handleAddToQueue() (tea.Model, tea.Cmd) {
	if m.backend == nil || m.focus != focusMain {
		return m, nil
	}
	tracks := m.filteredTracks()
	if (m.view != viewPlaylist && m.view != viewSearch) || len(tracks) == 0 || m.trackCursor >= len(tracks) {
		return m, nil
	}
	tr := tracks[m.trackCursor]
	return m, func() tea.Msg {
		err := m.backend.AddToQueue(m.ctx, tr.URI)
		return actionToastMsg{text: m.msg.QueuedToast, refreshQueue: true, err: err}
	}
}

func (m Model) cmdDelayedQueueLoad() tea.Cmd {
	return tea.Tick(550*time.Millisecond, func(time.Time) tea.Msg {
		return delayedQueueMsg{}
	})
}

func (m Model) cmdCheckSingleLiked(uri string) tea.Cmd {
	if uri == "" {
		return nil
	}
	return func() tea.Msg {
		states, err := m.data.CheckLiked(m.ctx, []string{uri})
		if err != nil {
			return nil
		}
		return likedCheckedMsg{states: states}
	}
}

func (m Model) cmdCheckTracksLiked(tracks []spotify.Track) tea.Cmd {
	if len(tracks) == 0 {
		return nil
	}
	uris := make([]string, 0, len(tracks))
	for _, tr := range tracks {
		if tr.URI != "" {
			uris = append(uris, tr.URI)
		}
	}
	return func() tea.Msg {
		states, err := m.data.CheckLiked(m.ctx, uris)
		if err != nil {
			return nil
		}
		return likedCheckedMsg{states: states}
	}
}

func (m Model) cmdTick() tea.Cmd {
	return tea.Tick(100*time.Millisecond, func(t time.Time) tea.Msg {
		return tickMsg(t)
	})
}

func clamp(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}
