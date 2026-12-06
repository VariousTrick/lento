package ui

import (
	"context"
	"image"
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
	queue            []player.QueueTrack
	queueCursor      int
	queueTop         int
	likedMap         map[string]bool
	likedMetaMap     map[string]bool
	likedIndexLoaded bool
	likedIndexing    bool
	showHelp         bool
	toast            string
	toastUntil       time.Time
	errUntil         time.Time
	settingCursor    int
	settingNotice    string
	settingEditing   bool
	settingInput     string

	// 播放引擎状态与封面渲染
	backendStarting  bool
	nowURI           string
	nowName          string
	nowArtist        string
	nowArtistURI     string
	nowArtists       []spotify.ArtistRef
	nowAlbum         string
	nowAlbumURI      string
	nowAudio         string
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
	posMs            int64
	durationMs       int64
	lastSyncAt       time.Time
	volume           int
	mprisSrv         *mpris.Server
	mprisCh          chan mprisActionMsg
	artistPicker     []spotify.ArtistRef
	pickerCursor     int
	tickActive       bool
	uiVer            uint64
	renderCache      *uiRenderCache
}

type uiRenderCache struct {
	headerVer uint64
	headerStr string
	headerH   int
	bodyVer   uint64
	bodyH     int
	bodyStr   string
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
		ctx:               ctx,
		cfg:               cfg,
		tokenMgr:          tokenMgr,
		data:              data,
		msg:               msg,
		styles:            newThemeStyles(),
		focus:             focusMain,
		view:              viewHome,
		coverProto:        resolveCoverProtocol(cfg.CoverMode),
		searchInput:       ti,
		filterInput:       fi,
		libAll:            []spotify.LibraryItem{liked},
		homeCovers:        make(map[string]image.Image),
		homeCoversLoading: make(map[string]bool),
		likedMap:          make(map[string]bool),
		likedMetaMap:      make(map[string]bool),
		loading:           true,
		backendStarting:   true,
		shuffle:           cfg.Playback.Shuffle,
		repeatMode:        cfg.Playback.RepeatMode,
		volume:            cfg.Playback.Volume,
		lastLyricsActive:  -1,
		lyricsCursor:      -1,
		uiVer:             1,
		renderCache:       &uiRenderCache{},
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
	)
}

func (m Model) Update(rawMsg tea.Msg) (tea.Model, tea.Cmd) {
	// 仅在非 tick/纯图形重绘消息时递增 uiVer，使每秒进度刷新复用已渲染好的顶栏与主体区块缓存。
	switch rawMsg.(type) {
	case tickMsg, drawGraphicMsg:
	default:
		m.uiVer++
	}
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
		if !m.playing && m.toast == "" && m.statusErr == "" {
			m.tickActive = false
			return m, nil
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
			return m, m.ensureTick()
		}
		m.toast = msg.text
		m.toastUntil = time.Now().Add(3 * time.Second)
		if msg.refreshQueue {
			return m, tea.Batch(m.cmdLoadQueue(), m.ensureTick())
		}
		return m, m.ensureTick()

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
		if cmd := m.ensureTick(); cmd != nil {
			cmds = append(cmds, cmd)
		}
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
		if cmd := m.ensureTick(); cmd != nil {
			cmds = append(cmds, cmd)
		}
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

func (m *Model) ensureTick() tea.Cmd {
	if m.tickActive || (!m.playing && m.toast == "" && m.statusErr == "") {
		return nil
	}
	m.tickActive = true
	return m.cmdTick()
}

func (m Model) cmdTick() tea.Cmd {
	// 常规页面播放以 1s 刷新匹配底栏秒级进度，仅全屏歌词同步时保持 100ms 精度；暂停后自动停表零空转。
	interval := 1000 * time.Millisecond
	if m.playing && m.view == viewLyrics {
		interval = 100 * time.Millisecond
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
