package ui

import (
	"context"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"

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
)

type libFilter int

const (
	filterAll libFilter = iota
	filterPlaylist
	filterAlbum
)

// Model 为 lento 主界面 Bubble Tea 状态模型。
type Model struct {
	ctx     context.Context
	data    *spotify.Client
	backend player.Backend
	events  <-chan player.Event
	msg     i18n.Messages
	styles  themeStyles

	width  int
	height int

	focus     focusArea
	view      mainView
	libFilter libFilter
	hideLeft  bool
	hideRight bool

	searching   bool
	searchInput textinput.Model

	// 左栏音乐库状态
	libAll    []spotify.LibraryItem
	libCursor int

	// 主页卡片状态
	homeSections []spotify.HomeSection
	homeCards    []spotify.HomeCard
	homeCursor   int

	// 曲目列表状态（歌单 / 搜索共用）
	listTitle   string
	contextURI  string
	tracks      []spotify.Track
	trackCursor int
	loading     bool
	statusErr   string

	// 当前播放状态与本地 100ms 进度插值锚点
	nowURI      string
	nowName     string
	nowArtist   string
	nowAlbum    string
	nowCoverURL string
	nowCoverArt string
	playing     bool
	posMs       int64
	durationMs  int64
	lastSyncAt  time.Time
	volume      int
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
	tracks     []spotify.Track
	err        error
}

type searchLoadedMsg struct {
	tracks []spotify.Track
	err    error
}

type playerEventMsg struct {
	ev player.Event
}

type playerClosedMsg struct{}

type coverMsg struct {
	url string
	art string
}

type tickMsg time.Time

// NewModel 构建主界面模型，注入已就绪的 DataProvider、PlaybackBackend 与多语言包。
func NewModel(
	ctx context.Context,
	data *spotify.Client,
	backend player.Backend,
	events <-chan player.Event,
	msg i18n.Messages,
) Model {
	ti := textinput.New()
	ti.Placeholder = msg.SearchPlaceholder
	ti.CharLimit = 80
	ti.Width = 36

	liked := spotify.LibraryItem{
		URI:  "spotify:liked",
		ID:   "liked",
		Kind: spotify.KindLiked,
		Name: msg.LikedSongs,
	}

	return Model{
		ctx:         ctx,
		data:        data,
		backend:     backend,
		events:      events,
		msg:         msg,
		styles:      newThemeStyles(),
		focus:       focusMain,
		view:        viewHome,
		searchInput: ti,
		libAll:      []spotify.LibraryItem{liked},
		loading:     true,
		volume:      100,
	}
}

func (m Model) Init() tea.Cmd {
	return tea.Batch(
		m.cmdLoadLibrary(),
		m.cmdLoadHome(),
		m.cmdNextPlayerEvent(),
		m.cmdTick(),
	)
}

func (m Model) Update(rawMsg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := rawMsg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		return m, nil

	case tickMsg:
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
		return m, nil

	case tracksLoadedMsg:
		m.loading = false
		if msg.err != nil {
			m.statusErr = msg.err.Error()
			return m, nil
		}
		m.listTitle = msg.title
		m.contextURI = msg.contextURI
		m.tracks = msg.tracks
		m.trackCursor = 0
		m.view = viewPlaylist
		m.focus = focusMain
		return m, nil

	case searchLoadedMsg:
		m.loading = false
		if msg.err != nil {
			m.statusErr = msg.err.Error()
			return m, nil
		}
		m.tracks = msg.tracks
		m.trackCursor = 0
		m.contextURI = ""
		m.view = viewSearch
		m.focus = focusMain
		return m, nil

	case coverMsg:
		if msg.url == m.nowCoverURL {
			m.nowCoverArt = msg.art
		}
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

	switch msg.String() {
	case "q", "ctrl+c":
		return m, tea.Quit
	case "/":
		m.searching = true
		m.searchInput.Focus()
		m.view = viewSearch
		return m, textinput.Blink
	case "1":
		m.view = viewHome
		m.focus = focusMain
		return m, nil
	case "2":
		m.view = viewQueue
		m.focus = focusMain
		return m, nil
	case "tab":
		if m.focus == focusLibrary {
			m.focus = focusMain
		} else {
			m.focus = focusLibrary
		}
		return m, nil
	case "[":
		m.hideLeft = !m.hideLeft
		return m, nil
	case "]":
		m.hideRight = !m.hideRight
		return m, nil
	case " ":
		if m.backend != nil {
			_ = m.backend.PlayPause(m.ctx)
		}
		return m, nil
	case "n":
		if m.backend != nil {
			_ = m.backend.Next(m.ctx)
		}
		return m, nil
	case "p":
		if m.backend != nil {
			_ = m.backend.Prev(m.ctx)
		}
		return m, nil
	case "-":
		m.volume = maxInt(0, m.volume-5)
		if m.backend != nil {
			_ = m.backend.SetVolume(m.ctx, m.volume)
		}
		return m, nil
	case "=", "+":
		m.volume = minInt(100, m.volume+5)
		if m.backend != nil {
			_ = m.backend.SetVolume(m.ctx, m.volume)
		}
		return m, nil
	case "f":
		if m.focus == focusLibrary {
			m.libFilter = (m.libFilter + 1) % 3
			m.libCursor = 0
		}
		return m, nil
	case "j", "down":
		m.moveCursor(1)
		return m, nil
	case "k", "up":
		m.moveCursor(-1)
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
		return m, nil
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

func (m *Model) moveCursor(delta int) {
	if m.focus == focusLibrary {
		items := m.filteredLibrary()
		if len(items) == 0 {
			return
		}
		m.libCursor = clamp(m.libCursor+delta, 0, len(items)-1)
		return
	}

	switch m.view {
	case viewHome:
		if len(m.homeCards) == 0 {
			return
		}
		m.homeCursor = clamp(m.homeCursor+delta, 0, len(m.homeCards)-1)
	case viewPlaylist, viewSearch:
		if len(m.tracks) == 0 {
			return
		}
		m.trackCursor = clamp(m.trackCursor+delta, 0, len(m.tracks)-1)
	}
}

func (m Model) handleEnter() (tea.Model, tea.Cmd) {
	if m.focus == focusLibrary {
		items := m.filteredLibrary()
		if m.libCursor < 0 || m.libCursor >= len(items) {
			return m, nil
		}
		target := items[m.libCursor]
		m.loading = true
		return m, m.cmdLoadCollection(target.Name, target.URI, target.Kind)
	}

	if m.view == viewHome {
		if m.homeCursor < 0 || m.homeCursor >= len(m.homeCards) {
			return m, nil
		}
		card := m.homeCards[m.homeCursor]
		m.loading = true
		return m, m.cmdLoadCollection(card.Title, card.URI, card.Kind)
	}

	if (m.view == viewPlaylist || m.view == viewSearch) && len(m.tracks) > 0 {
		tr := m.tracks[m.trackCursor]
		if m.backend == nil {
			return m, nil
		}
		ctxURI := m.contextURI
		offsetURI := tr.URI
		if ctxURI == "" || ctxURI == "spotify:liked" {
			// 搜索列表或暂未映射到独立 context URI 的列表，按单曲起播。
			ctxURI = tr.URI
			offsetURI = ""
		}
		if err := m.backend.PlayContext(m.ctx, ctxURI, offsetURI); err != nil {
			m.statusErr = err.Error()
		}
	}
	return m, nil
}

func (m *Model) applyPlayerEvent(ev player.Event) tea.Cmd {
	switch ev.Type {
	case player.EventMetadata:
		m.nowURI = ev.TrackURI
		m.nowName = ev.TrackName
		m.nowArtist = ev.Artist
		m.nowAlbum = ev.Album
		m.posMs = ev.PositionMs
		m.durationMs = ev.DurationMs
		m.lastSyncAt = time.Now()
		if ev.AlbumCoverURL != "" && ev.AlbumCoverURL != m.nowCoverURL {
			m.nowCoverURL = ev.AlbumCoverURL
			m.nowCoverArt = ""
			return m.cmdFetchCover(ev.AlbumCoverURL)
		}
	case player.EventPlaying:
		m.playing = true
		m.lastSyncAt = time.Now()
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
	case player.EventError:
		m.statusErr = ev.Message
	}
	return nil
}

func (m Model) filteredLibrary() []spotify.LibraryItem {
	if m.libFilter == filterAll {
		return m.libAll
	}
	out := make([]spotify.LibraryItem, 0, len(m.libAll))
	for _, it := range m.libAll {
		if m.libFilter == filterPlaylist && (it.Kind == spotify.KindPlaylist || it.Kind == spotify.KindLiked) {
			out = append(out, it)
		}
		if m.libFilter == filterAlbum && it.Kind == spotify.KindAlbum {
			out = append(out, it)
		}
	}
	return out
}

func (m Model) cmdLoadLibrary() tea.Cmd {
	return func() tea.Msg {
		playlists, err := m.data.GetLibraryItems(m.ctx, "Playlists", 50)
		if err != nil {
			return libraryLoadedMsg{err: err}
		}
		albums, err := m.data.GetLibraryItems(m.ctx, "Albums", 30)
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

func (m Model) cmdLoadCollection(title, uri string, kind spotify.LibraryKind) tea.Cmd {
	return func() tea.Msg {
		if kind == spotify.KindLiked {
			tracks, _, err := m.data.GetLikedTracks(m.ctx, 0, 50)
			return tracksLoadedMsg{title: title, contextURI: uri, tracks: tracks, err: err}
		}
		if kind == spotify.KindPlaylist {
			tracks, _, err := m.data.GetPlaylistTracks(m.ctx, uri, 0, 50)
			return tracksLoadedMsg{title: title, contextURI: uri, tracks: tracks, err: err}
		}
		return tracksLoadedMsg{title: title, contextURI: uri, tracks: nil}
	}
}

func (m Model) cmdSearch(q string) tea.Cmd {
	return func() tea.Msg {
		tracks, err := m.data.SearchTracks(m.ctx, q, 20)
		return searchLoadedMsg{tracks: tracks, err: err}
	}
}

func (m Model) cmdFetchCover(url string) tea.Cmd {
	return func() tea.Msg {
		art, err := renderCoverHalfBlock(m.ctx, url, 24, 12)
		if err != nil {
			return nil
		}
		return coverMsg{url: url, art: art}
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
