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
	"lento/internal/lyrics"
	"lento/internal/mpris"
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
	viewArtist
	viewSearch
	viewQueue
	viewLyrics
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

	// 主页卡片状态与封面缓存
	homeSections      []spotify.HomeSection
	homeCards         []spotify.HomeCard
	homeCursor        int
	homeCovers        map[string]image.Image
	homeCoversLoading map[string]bool

	// 艺人详情页状态
	artistDetail *spotify.ArtistDetail
	artistCursor int
	artistTop    int

	// 独立全屏歌词页状态
	lyricsLines    []lyrics.Line
	lyricsTrackURI string
	lyricsLoading  bool
	lyricsSource   string
	lyricsCoverArt string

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
	likedMap         map[string]bool
	likedMetaMap     map[string]bool
	likedIndexLoaded bool
	likedIndexing    bool
	showHelp      bool
	toast         string
	toastUntil    time.Time
	errUntil      time.Time
	settingCursor  int
	settingNotice  string
	settingEditing bool
	settingInput   string

	// 播放引擎状态与封面渲染
	backendStarting bool
	nowURI          string
	nowName         string
	nowArtist       string
	nowArtistURI    string
	nowArtists      []spotify.ArtistRef
	nowAlbum        string
	nowAlbumURI     string
	nowAudio        string
	nowCoverURL      string
	nowCoverImg      image.Image
	nowArtistBgURL   string
	nowArtistBgImg   image.Image
	nowCoverArt      string
	nowMiniCoverArt  string
	coverProto       CoverProtocol
	playing          bool
	shuffle          bool
	shuffleSynced    bool
	repeatMode       int // 0=关闭 1=列表循环 2=单曲循环
	repeatSynced     bool
	lastLyricsActive int
	lyricsCursor     int // -1 表示自动跟随当前播放句，>=0 表示用户正在浏览歌词准备跳转
	posMs           int64
	durationMs      int64
	lastSyncAt      time.Time
	volume          int
	mprisSrv        *mpris.Server
	mprisCh         chan mprisActionMsg
	artistPicker    []spotify.ArtistRef
	pickerCursor    int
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

type homeCoverLoadedMsg struct {
	url string
	img image.Image
}

type artistLoadedMsg struct {
	detail *spotify.ArtistDetail
	err    error
}

type lyricsLoadedMsg struct {
	trackURI string
	lines    []lyrics.Line
	source   string
}

type localizedTrackMsg struct {
	track spotify.Track
}

type artistBgLoadedMsg struct {
	artistURI string
	url       string
	img       image.Image
}

type lyricsBgPreparedMsg struct {
	key  string
	img  *image.RGBA
	w, h int
}

type lyricsTextPreparedMsg struct {
	key                  string
	img                  *image.RGBA
	row, col, cols, rows int
}

type backendErrMsg struct {
	err error
}

type drawGraphicMsg struct{}

type delayedQueueMsg struct{}

type likedCheckedMsg struct {
	states map[string]bool
}

type likedIndexMsg struct {
	uris []string
	keys []string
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
		libAll:            []spotify.LibraryItem{liked},
		homeCovers:        make(map[string]image.Image),
		homeCoversLoading: make(map[string]bool),
		likedMap:          make(map[string]bool),
		likedMetaMap:      make(map[string]bool),
		loading:         true,
		backendStarting: true,
		shuffle:          cfg.Playback.Shuffle,
		repeatMode:       cfg.Playback.RepeatMode,
		volume:           cfg.Playback.Volume,
		lastLyricsActive: -1,
		lyricsCursor:     -1,
	}
}

// CloseBackend 回收后台受管播放子进程与系统 MPRIS 服务。
func (m *Model) CloseBackend() {
	if m.mprisSrv != nil {
		m.mprisSrv.Close()
		m.mprisSrv = nil
	}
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
		return m, tea.Batch(m.cmdSyncSavedPlaybackState(), m.cmdNextPlayerEvent(), m.cmdLoadQueue(), m.initMPRIS())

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
		if m.view == viewLyrics && m.coverProto == ProtoKitty && len(m.lyricsLines) > 0 {
			active := lyrics.ActiveIndex(m.lyricsLines, m.posMs)
			if active != m.lastLyricsActive {
				m.lastLyricsActive = active
				return m, tea.Batch(m.cmdTick(), m.scheduleGraphicRedraw())
			}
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
		return m, tea.Batch(m.cmdFetchHomeCovers(msg.sections), m.scheduleGraphicRedraw())

	case homeCoverLoadedMsg:
		delete(m.homeCoversLoading, msg.url)
		if msg.img != nil {
			m.homeCovers[msg.url] = msg.img
		}
		if m.view == viewHome {
			return m, m.scheduleGraphicRedraw()
		}
		return m, nil

	case artistLoadedMsg:
		m.loading = false
		if msg.err != nil {
			m.statusErr = msg.err.Error()
			return m, nil
		}
		m.pushHistory()
		m.clearListFilter()
		m.artistDetail = msg.detail
		m.artistCursor = 0
		m.artistTop = 0
		m.view = viewArtist
		m.focus = focusMain
		m.cleanupLeftoverKittyLayers(viewArtist)
		return m, m.scheduleGraphicRedraw()

	case lyricsLoadedMsg:
		if msg.trackURI == m.nowURI {
			m.lyricsLoading = false
			m.lyricsLines = msg.lines
			m.lyricsSource = msg.source
			if m.view == viewLyrics {
				return m, m.scheduleGraphicRedraw()
			}
		}
		return m, nil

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
				if k := normalizeTrackKey(tr.Name, tr.Artist); k != "" {
					m.likedMetaMap[k] = true
				}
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
			m.cleanupLeftoverKittyLayers(viewPlaylist)
			if msg.kind != spotify.KindLiked && m.cfg.ShowTrackLiked {
				return m, tea.Batch(m.cmdCheckTracksLiked(msg.tracks), m.scheduleGraphicRedraw())
			}
			return m, m.scheduleGraphicRedraw()
		}
		if msg.contextURI != m.contextURI || msg.kind != m.listKind {
			return m, nil
		}
		m.tracks = append(m.tracks, msg.tracks...)
		m.listTotal = msg.total
		var cmds []tea.Cmd
		if msg.kind != spotify.KindLiked && m.cfg.ShowTrackLiked {
			cmds = append(cmds, m.cmdCheckTracksLiked(msg.tracks))
		}
		// 若用户正在使用 / 本地过滤，按需自动链式拉全剩余分页以便搜索全歌单。
		if (m.filtering || m.filterInput.Value() != "") && len(m.tracks) < m.listTotal && len(msg.tracks) > 0 {
			m.loadingMore = true
			cmds = append(cmds, m.cmdLoadCollection(m.listTitle, m.contextURI, m.listKind, len(m.tracks)))
		}
		return m, tea.Batch(cmds...)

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
		m.cleanupLeftoverKittyLayers(viewSearch)
		if m.cfg.ShowTrackLiked {
			return m, tea.Batch(m.cmdCheckTracksLiked(msg.tracks), m.scheduleGraphicRedraw())
		}
		return m, m.scheduleGraphicRedraw()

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

	case likedIndexMsg:
		m.likedIndexing = false
		m.likedIndexLoaded = true
		for _, u := range msg.uris {
			m.likedMap[u] = true
		}
		for _, k := range msg.keys {
			m.likedMetaMap[k] = true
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
		var cmds []tea.Cmd
		if msg.track.URI == m.nowURI {
			m.nowName = msg.track.Name
			if msg.track.Artist != "" {
				m.nowArtist = msg.track.Artist
			}
			if msg.track.ArtistURI != "" {
				m.nowArtistURI = msg.track.ArtistURI
				m.nowArtists = msg.track.Artists
				// 仅在处于全屏歌词页且需要艺人模糊背景时才按需拉取艺人详情与图片。
				if m.view == viewLyrics && m.cfg.LyricsBg == "artist" && m.nowArtistBgImg == nil {
					cmds = append(cmds, m.cmdFetchArtistBg(m.nowArtistURI))
				}
			}
			if msg.track.Album != "" {
				m.nowAlbum = msg.track.Album
			}
			if msg.track.AlbumURI != "" {
				m.nowAlbumURI = msg.track.AlbumURI
			}
			m.syncMPRIS()
		}
		return m, tea.Batch(cmds...)

	case artistBgLoadedMsg:
		if msg.artistURI == m.nowArtistURI && msg.img != nil {
			m.nowArtistBgURL = msg.url
			m.nowArtistBgImg = msg.img
			if m.view == viewLyrics {
				return m, m.scheduleGraphicRedraw()
			}
		}
		return m, nil

	case lyricsBgPreparedMsg:
		if msg.key == pendingLyricsBgKey {
			pendingLyricsBgKey = ""
		}
		if m.view == viewLyrics && m.coverProto == ProtoKitty && msg.img != nil {
			drawKittyRGBA(msg.img, lyricsBgKittyID, 1, 1, msg.w, msg.h, -1)
			lastLyricsBgKey = msg.key
		}
		return m, nil

	case lyricsTextPreparedMsg:
		if msg.key == pendingLyricsTextKey {
			pendingLyricsTextKey = ""
		}
		if m.view == viewLyrics && m.coverProto == ProtoKitty && msg.img != nil {
			drawKittyRGBA(msg.img, lyricsTextKittyID, msg.row, msg.col, msg.cols, msg.rows, 1)
			lastLyricsTextKey = msg.key
		}
		return m, nil

	case backendErrMsg:
		if msg.err != nil {
			m.statusErr = msg.err.Error()
			m.errUntil = time.Now().Add(5 * time.Second)
		} else {
			m.statusErr = ""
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
		cmd := m.drawCoverGraphicIfVisible()
		return m, cmd

	case playerEventMsg:
		cmd := m.applyPlayerEvent(msg.ev)
		return m, tea.Batch(cmd, m.cmdNextPlayerEvent())

	case mprisActionMsg:
		return m, m.handleMPRISAction(msg)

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
			cmds := []tea.Cmd{}
			if idxCmd := m.ensureLikedIndexLoaded(); idxCmd != nil {
				cmds = append(cmds, idxCmd)
			}
			if m.listKind != spotify.KindLiked && len(m.tracks) > 0 {
				cmds = append(cmds, m.cmdCheckTracksLiked(m.tracks))
			}
			return m, tea.Batch(cmds...)
		} else {
			m.toast = m.msg.TrackLikedOffToast
		}
		return m, nil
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

func (m Model) cleanupLeftoverKittyLayers(nextView mainView) {
	if m.coverProto != ProtoKitty {
		return
	}
	if nextView != viewHome {
		deleteKittyCoverRange(homeKittyBaseID, homeKittyMaxID)
		lastDrawnHome = nil
	}
	if nextView != viewLyrics {
		clearLyricsKittyLayers()
	}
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

func (m *Model) applyPlayerEvent(ev player.Event) tea.Cmd {
	switch ev.Type {
	case player.EventMetadata:
		m.nowURI = ev.TrackURI
		m.nowName = ev.TrackName
		m.nowArtist = ev.Artist
		m.nowArtistURI = ""
		m.nowArtists = nil
		m.nowArtistBgURL = ""
		m.nowArtistBgImg = nil
		m.lastLyricsActive = -1
		m.lyricsCursor = -1
		m.nowAlbum = ev.Album
		m.nowAlbumURI = ""
		m.nowAudio = ev.AudioInfo
		m.posMs = ev.PositionMs
		m.durationMs = ev.DurationMs
		m.lastSyncAt = time.Now()
		m.lyricsLines = nil
		m.lyricsTrackURI = ""
		m.lyricsSource = ""
		cmds := []tea.Cmd{
			m.cmdDelayedQueueLoad(),
			m.cmdFetchLocalizedTrack(ev.TrackURI),
			m.cmdCheckSingleLiked(ev.TrackURI),
		}
		if idxCmd := m.ensureLikedIndexLoaded(); idxCmd != nil {
			cmds = append(cmds, idxCmd)
		}
		// go-librespot 在未起播或 listJob 尚未完成前会忽略 /player/shuffle_context；
		// 仅在真正收到引擎确认的 EventShuffle{true} 后才置位 shuffleSynced，未确认前会在元数据/开播阶段补同步。
		if !m.shuffleSynced && m.shuffle && m.backend != nil {
			cmds = append(cmds, m.cmdApplyShuffle(true))
		}
		if !m.repeatSynced && m.repeatMode != 0 && m.backend != nil {
			mode := m.repeatMode
			cmds = append(cmds, m.cmdBackendExec(func(b player.Backend) error {
				applyRepeatMode(m.ctx, b, mode)
				return nil
			}))
		}
		if m.view == viewLyrics {
			cmds = append(cmds, m.ensureLyricsLoaded())
		}
		if ev.AlbumCoverURL != "" && ev.AlbumCoverURL != m.nowCoverURL {
			m.nowCoverURL = ev.AlbumCoverURL
			m.nowCoverImg = nil
			m.nowCoverArt = ""
			m.lyricsCoverArt = ""
			cmds = append(cmds, m.cmdFetchCover(ev.AlbumCoverURL))
		}
		m.syncMPRIS()
		return tea.Batch(cmds...)
	case player.EventQueue:
		return m.cmdLoadQueue()
	case player.EventPlaying:
		m.playing = true
		m.lastSyncAt = time.Now()
		var cmds []tea.Cmd
		if len(m.queue) == 0 {
			cmds = append(cmds, m.cmdLoadQueue())
		}
		if !m.shuffleSynced && m.shuffle && m.backend != nil {
			cmds = append(cmds, m.cmdApplyShuffle(true))
		}
		if !m.repeatSynced && m.repeatMode != 0 && m.backend != nil {
			mode := m.repeatMode
			cmds = append(cmds, m.cmdBackendExec(func(b player.Backend) error {
				applyRepeatMode(m.ctx, b, mode)
				return nil
			}))
		}
		m.syncMPRIS()
		return tea.Batch(cmds...)
	case player.EventPaused:
		m.playing = false
		m.syncMPRIS()
	case player.EventStopped:
		m.playing = false
		m.shuffleSynced = false
		m.repeatSynced = false
		m.posMs = 0
		m.syncMPRIS()
	case player.EventSeek:
		m.posMs = ev.PositionMs
		m.durationMs = ev.DurationMs
		m.lastSyncAt = time.Now()
		if m.mprisSrv != nil {
			m.mprisSrv.EmitSeeked(m.posMs * 1000)
		}
	case player.EventVolume:
		m.volume = ev.Volume
		m.syncMPRIS()
	case player.EventShuffle:
		// 引擎在尚未完成初始随机同步前会广播默认 false，此时不能覆盖用户持久化的随机偏好。
		if !m.shuffleSynced && m.cfg.Playback.Shuffle && !ev.Shuffle {
			break
		}
		if ev.Shuffle {
			m.shuffleSynced = true
		}
		m.shuffle = ev.Shuffle
		m.syncMPRIS()
	case player.EventRepeatContext:
		if !m.repeatSynced && m.cfg.Playback.RepeatMode != 0 && !ev.Repeat {
			break
		}
		if ev.Repeat {
			m.repeatSynced = true
			m.repeatMode = 1
		} else if m.repeatMode == 1 {
			m.repeatMode = 0
		}
		m.syncMPRIS()
	case player.EventRepeatTrack:
		if !m.repeatSynced && m.cfg.Playback.RepeatMode != 0 && !ev.Repeat {
			break
		}
		if ev.Repeat {
			m.repeatSynced = true
			m.repeatMode = 2
		} else if m.repeatMode == 2 {
			m.repeatMode = 0
		}
		m.syncMPRIS()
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
	applyRepeatMode(m.ctx, m.backend, m.repeatMode)
}

func applyRepeatMode(ctx context.Context, b player.Backend, mode int) {
	if b == nil {
		return
	}
	switch mode {
	case 0:
		_ = b.SetRepeat(ctx, false)
		_ = b.SetRepeatTrack(ctx, false)
	case 1:
		_ = b.SetRepeatTrack(ctx, false)
		_ = b.SetRepeat(ctx, true)
	case 2:
		_ = b.SetRepeat(ctx, false)
		_ = b.SetRepeatTrack(ctx, true)
	}
}

func (m Model) cmdBackendExec(fn func(player.Backend) error) tea.Cmd {
	if m.backend == nil {
		return nil
	}
	b := m.backend
	return func() tea.Msg {
		return backendErrMsg{err: fn(b)}
	}
}

func (m *Model) refreshCoverRender() {
	if m.nowCoverImg == nil {
		m.nowCoverArt = ""
		m.nowMiniCoverArt = ""
		m.lyricsCoverArt = ""
		return
	}
	if m.coverProto == ProtoHalfBlock {
		m.nowCoverArt = encodeHalfBlock(m.nowCoverImg, 24, 12)
		m.nowMiniCoverArt = encodeHalfBlock(m.nowCoverImg, 8, 4)
		m.lyricsCoverArt = encodeHalfBlock(m.nowCoverImg, 28, 14)
		return
	}
	m.nowCoverArt = emptyPlaceholder(24, 12)
	m.nowMiniCoverArt = emptyPlaceholder(8, 4)
	m.lyricsCoverArt = emptyPlaceholder(28, 14)
}

func (m Model) drawCoverGraphicIfVisible() tea.Cmd {
	if m.showHelp || len(m.artistPicker) > 0 || m.coverProto == ProtoHalfBlock {
		return nil
	}

	// 独立全屏歌词页（模糊背景 + 左侧大封面 + 右侧大字歌词）
	if m.view == viewLyrics {
		if m.coverProto == ProtoKitty {
			deleteKittyCoverRange(homeKittyBaseID, homeKittyMaxID)
			deleteKittyCoverByID(2)
			lastDrawnHome = nil
		}
		return m.drawLyricsGraphics()
	}

	if m.coverProto == ProtoKitty {
		clearLyricsKittyLayers()
	}

	// 1. 右栏大封面（imageID=1）
		if m.nowCoverImg != nil && !m.hideRight && m.width >= 120 {
			col := m.width - 27
			row := 7
			if col >= 1 {
				if m.coverProto == ProtoKitty {
					drawKittyCover(m.nowCoverImg, 1, row, col, 24, 12)
				} else if m.coverProto == ProtoSixel {
					drawSixelCover(m.nowCoverImg, row, col, 24, 12)
				}
			}
		} else if m.coverProto == ProtoKitty {
			deleteKittyCoverByID(1)
		}

		// 2. 主页卡片高清小封面（imageID=100..160）
		if m.view == viewHome {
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
			innerW := maxInt(16, mainW-4)
			innerH := maxInt(4, m.height-11)
			startCol := leftW + 3
			startRow := 5
			_, visible := m.layoutHomeGrid(startCol, startRow, innerW, innerH)
			m.drawHomeCoverGraphics(visible)
		} else if m.coverProto == ProtoKitty {
			deleteKittyCoverRange(homeKittyBaseID, homeKittyMaxID)
			lastDrawnHome = nil
		}

	// 3. 底栏左侧小封面（imageID=2）
	if m.nowCoverImg != nil && m.width >= 60 && m.height >= 10 {
		miniRow := m.height - 4
		miniCol := 3
		if m.coverProto == ProtoKitty {
			drawKittyCover(m.nowCoverImg, 2, miniRow, miniCol, 8, 4)
		} else if m.coverProto == ProtoSixel {
			drawSixelCover(m.nowCoverImg, miniRow, miniCol, 8, 4)
		}
	}
	return nil
}

func (m Model) redrawIfHome() tea.Cmd {
	if m.view != viewHome && m.view != viewLyrics {
		return nil
	}
	return m.scheduleGraphicRedraw()
}

func (m Model) scheduleGraphicRedraw() tea.Cmd {
	if m.coverProto == ProtoHalfBlock {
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

func (m Model) cmdApplyShuffle(enabled bool) tea.Cmd {
	if m.backend == nil {
		return nil
	}
	b := m.backend
	return func() tea.Msg {
		// 稍等引擎 listJob 完成 state.tracks 挂载后再下发 shuffle，并留出异步洗牌时间再刷新队列。
		time.Sleep(150 * time.Millisecond)
		_ = b.SetShuffle(m.ctx, enabled)
		time.Sleep(500 * time.Millisecond)
		return delayedQueueMsg{}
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
		if kind == spotify.KindArtist {
			detail, err := m.data.GetArtistDetail(m.ctx, uri)
			return artistLoadedMsg{detail: detail, err: err}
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

func (m Model) ensureArtistBgLoaded() tea.Cmd {
	if m.cfg.LyricsBg != "artist" || m.nowArtistURI == "" || m.nowArtistBgImg != nil {
		return nil
	}
	return m.cmdFetchArtistBg(m.nowArtistURI)
}

func (m Model) cmdFetchArtistBg(artistURI string) tea.Cmd {
	if !strings.HasPrefix(artistURI, "spotify:artist:") {
		return nil
	}
	return func() tea.Msg {
		detail, err := m.data.GetArtistDetail(m.ctx, artistURI)
		if err != nil || detail == nil || detail.BackgroundURL == "" {
			return nil
		}
		img, err := fetchCoverImage(m.ctx, detail.BackgroundURL)
		if err != nil {
			return nil
		}
		return artistBgLoadedMsg{artistURI: artistURI, url: detail.BackgroundURL, img: img}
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
	targetName := m.nowName
	targetArtist := m.nowArtist
	tracks := m.filteredTracks()
	if m.focus == focusMain && (m.view == viewPlaylist || m.view == viewSearch) && len(tracks) > 0 && m.trackCursor < len(tracks) {
		tr := tracks[m.trackCursor]
		targetURI = tr.URI
		targetName = tr.Name
		targetArtist = tr.Artist
	}
	if targetURI == "" {
		return m, nil
	}
	nextLiked := !m.isTrackLiked(targetURI, targetName, targetArtist)
	m.likedMap[targetURI] = nextLiked
	if k := normalizeTrackKey(targetName, targetArtist); k != "" {
		m.likedMetaMap[k] = nextLiked
	}

	toastText := m.msg.LikedToast
	if !nextLiked {
		toastText = m.msg.UnlikedToast
	}
	return m, func() tea.Msg {
		err := m.data.SetLiked(m.ctx, targetURI, nextLiked)
		return actionToastMsg{text: toastText, err: err}
	}
}

func normalizeTrackKey(name, artist string) string {
	n := strings.ToLower(strings.TrimSpace(name))
	for _, sep := range []string{" (", " （", " - "} {
		if idx := strings.Index(n, sep); idx > 0 {
			n = strings.TrimSpace(n[:idx])
		}
	}
	if n == "" {
		return ""
	}
	a := strings.ToLower(strings.TrimSpace(artist))
	if idx := strings.Index(a, ","); idx > 0 {
		a = strings.TrimSpace(a[:idx])
	}
	return n + "|" + a
}

func (m Model) isTrackLiked(uri, name, artist string) bool {
	if uri != "" {
		if saved, ok := m.likedMap[uri]; ok && saved {
			return true
		}
	}
	if k := normalizeTrackKey(name, artist); k != "" {
		return m.likedMetaMap[k]
	}
	return false
}

func (m *Model) ensureLikedIndexLoaded() tea.Cmd {
	if m.likedIndexLoaded || m.likedIndexing {
		return nil
	}
	m.likedIndexing = true
	return func() tea.Msg {
		var uris, keys []string
		offset := 0
		const page = 100
		for offset < 2000 {
			tracks, total, err := m.data.GetLikedTracks(m.ctx, offset, page)
			if err != nil || len(tracks) == 0 {
				break
			}
			for _, tr := range tracks {
				if tr.URI != "" {
					uris = append(uris, tr.URI)
				}
				if k := normalizeTrackKey(tr.Name, tr.Artist); k != "" {
					keys = append(keys, k)
				}
			}
			offset += len(tracks)
			if offset >= total {
				break
			}
		}
		return likedIndexMsg{uris: uris, keys: keys}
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

func (m *Model) ensureLyricsLoaded() tea.Cmd {
	if m.nowURI == "" || (m.lyricsTrackURI == m.nowURI && (len(m.lyricsLines) > 0 || m.lyricsLoading)) {
		return nil
	}
	m.lyricsTrackURI = m.nowURI
	m.lyricsLoading = true
	m.lyricsLines = nil
	m.lyricsSource = ""

	uri := m.nowURI
	trackID := strings.TrimPrefix(uri, "spotify:track:")
	name := m.nowName
	artist := m.nowArtist
	album := m.nowAlbum
	dur := m.durationMs

	return func() tea.Msg {
		spLines, timed, err := m.data.GetLyrics(m.ctx, trackID)
		if err == nil && timed && len(spLines) > 0 {
			out := make([]lyrics.Line, 0, len(spLines))
			for _, l := range spLines {
				out = append(out, lyrics.Line{StartMs: l.StartMs, Words: l.Words})
			}
			return lyricsLoadedMsg{trackURI: uri, lines: out, source: "Spotify"}
		}

		// Spotify 无原生同步歌词时自动降级到 LRCLIB。
		lrcLines, ok, _ := lyrics.FetchLRCLIB(m.ctx, name, artist, album, dur)
		if ok && len(lrcLines) > 0 {
			return lyricsLoadedMsg{trackURI: uri, lines: lrcLines, source: "LRCLIB"}
		}
		return lyricsLoadedMsg{trackURI: uri}
	}
}

func (m Model) handleOpenTrackArtist(usePlaying bool) (tea.Model, tea.Cmd) {
	var artists []spotify.ArtistRef
	artistURI := ""
	trackURI := ""
	if !usePlaying && m.focus == focusMain && (m.view == viewPlaylist || m.view == viewSearch) {
		tracks := m.filteredTracks()
		if m.trackCursor >= 0 && m.trackCursor < len(tracks) {
			tr := tracks[m.trackCursor]
			artists = tr.Artists
			artistURI = tr.ArtistURI
			trackURI = tr.URI
		}
	} else {
		artists = m.nowArtists
		artistURI = m.nowArtistURI
		trackURI = m.nowURI
	}

	if len(artists) > 1 {
		m.artistPicker = artists
		m.pickerCursor = 0
		if m.coverProto == ProtoKitty {
			clearKittyCover()
		}
		return m, nil
	}
	if artistURI == "" && len(artists) == 1 {
		artistURI = artists[0].URI
	}
	if artistURI == "" && trackURI == "" {
		return m, nil
	}
	return m, m.cmdLoadArtistByURI(artistURI, trackURI)
}

func (m Model) cmdLoadArtistByURI(artistURI, trackURI string) tea.Cmd {
	return func() tea.Msg {
		uri := artistURI
		if uri == "" {
			tr, err := m.data.GetTrack(m.ctx, trackURI)
			if err != nil || tr.ArtistURI == "" {
				return artistLoadedMsg{err: err}
			}
			uri = tr.ArtistURI
		}
		detail, err := m.data.GetArtistDetail(m.ctx, uri)
		return artistLoadedMsg{detail: detail, err: err}
	}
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

func (m Model) handleOpenTrackAlbum() (tea.Model, tea.Cmd) {
	albumURI := m.nowAlbumURI
	albumName := m.nowAlbum
	trackURI := m.nowURI
	if m.focus == focusMain && (m.view == viewPlaylist || m.view == viewSearch) {
		tracks := m.filteredTracks()
		if m.trackCursor >= 0 && m.trackCursor < len(tracks) {
			tr := tracks[m.trackCursor]
			albumURI = tr.AlbumURI
			albumName = tr.Album
			trackURI = tr.URI
		}
	}
	if albumURI != "" {
		m.loading = true
		return m, m.cmdLoadCollection(albumName, albumURI, spotify.KindAlbum, 0)
	}
	if trackURI == "" {
		return m, nil
	}
	m.loading = true
	return m, func() tea.Msg {
		tr, err := m.data.GetTrack(m.ctx, trackURI)
		if err != nil || tr.AlbumURI == "" {
			return tracksLoadedMsg{err: err}
		}
		tracks, total, err := m.data.GetAlbumTracks(m.ctx, tr.AlbumURI, 0, 100)
		return tracksLoadedMsg{title: tr.Album, contextURI: tr.AlbumURI, kind: spotify.KindAlbum, offset: 0, total: total, tracks: tracks, err: err}
	}
}

func (m *Model) cmdFetchHomeCovers(sections []spotify.HomeSection) tea.Cmd {
	urls := collectMissingHomeCoverURLs(sections, m.homeCovers, m.homeCoversLoading)
	if len(urls) == 0 {
		return nil
	}
	cmds := make([]tea.Cmd, 0, len(urls))
	for _, u := range urls {
		coverURL := u
		m.homeCoversLoading[coverURL] = true
		cmds = append(cmds, func() tea.Msg {
			img, err := fetchCoverImage(m.ctx, coverURL)
			if err != nil {
				return homeCoverLoadedMsg{url: coverURL}
			}
			return homeCoverLoadedMsg{url: coverURL, img: img}
		})
	}
	return tea.Batch(cmds...)
}

func (m Model) cmdTick() tea.Cmd {
	// 待机降频至 1s、常规播放 250ms，仅全屏歌词同步时保持 100ms 高精度，大幅降低空转重绘开销。
	interval := 1000 * time.Millisecond
	if m.playing {
		if m.view == viewLyrics {
			interval = 100 * time.Millisecond
		} else {
			interval = 250 * time.Millisecond
		}
	}
	return tea.Tick(interval, func(t time.Time) tea.Msg {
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
