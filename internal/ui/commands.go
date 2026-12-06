package ui

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"lento/internal/lyrics"
	"lento/internal/player"
	"lento/internal/spotify"
)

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
