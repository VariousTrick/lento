package ui

import (
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"lento/internal/mpris"
	"lento/internal/player"
)

type mprisActionKind int

const (
	mprisPlay mprisActionKind = iota
	mprisPause
	mprisPlayPause
	mprisStop
	mprisNext
	mprisPrev
	mprisSeekDelta
	mprisSetPos
	mprisSetShuffle
	mprisSetLoop
	mprisSetVolume
	mprisQuit
)

type mprisActionMsg struct {
	kind    mprisActionKind
	num     int64
	flag    bool
	text    string
	volume  float64
	hasChan bool
}

func (m *Model) initMPRIS() tea.Cmd {
	if m.mprisSrv != nil {
		return nil
	}
	ch := make(chan mprisActionMsg, 16)
	send := func(msg mprisActionMsg) {
		select {
		case ch <- msg:
		default:
		}
	}

	srv, err := mpris.Start(mpris.Handlers{
		Play:          func() { send(mprisActionMsg{kind: mprisPlay}) },
		Pause:         func() { send(mprisActionMsg{kind: mprisPause}) },
		PlayPause:     func() { send(mprisActionMsg{kind: mprisPlayPause}) },
		Stop:          func() { send(mprisActionMsg{kind: mprisStop}) },
		Next:          func() { send(mprisActionMsg{kind: mprisNext}) },
		Previous:      func() { send(mprisActionMsg{kind: mprisPrev}) },
		Seek:          func(offsetUs int64) { send(mprisActionMsg{kind: mprisSeekDelta, num: offsetUs}) },
		SetPosition:   func(posUs int64) { send(mprisActionMsg{kind: mprisSetPos, num: posUs}) },
		SetShuffle:    func(en bool) { send(mprisActionMsg{kind: mprisSetShuffle, flag: en}) },
		SetLoopStatus: func(st string) { send(mprisActionMsg{kind: mprisSetLoop, text: st}) },
		SetVolume:     func(v float64) { send(mprisActionMsg{kind: mprisSetVolume, volume: v}) },
		Quit:          func() { send(mprisActionMsg{kind: mprisQuit}) },
	})
	if err != nil {
		// 无 D-Bus 会话时静默禁用，不影响核心终端播放体验。
		return nil
	}

	m.mprisSrv = srv
	m.mprisCh = ch
	m.syncMPRIS()
	return m.cmdNextMPRISAction()
}

func (m Model) cmdNextMPRISAction() tea.Cmd {
	if m.mprisCh == nil {
		return nil
	}
	ch := m.mprisCh
	return func() tea.Msg {
		act, ok := <-ch
		if !ok {
			return nil
		}
		act.hasChan = true
		return act
	}
}

func (m *Model) handleMPRISAction(act mprisActionMsg) tea.Cmd {
	var cmds []tea.Cmd
	if act.hasChan {
		cmds = append(cmds, m.cmdNextMPRISAction())
	}

	switch act.kind {
	case mprisPlay:
		if !m.playing {
			cmds = append(cmds, m.cmdBackendExec(func(b player.Backend) error { return b.PlayPause(m.ctx) }))
		}
	case mprisPause, mprisStop:
		if m.playing {
			cmds = append(cmds, m.cmdBackendExec(func(b player.Backend) error { return b.PlayPause(m.ctx) }))
		}
	case mprisPlayPause:
		cmds = append(cmds, m.cmdBackendExec(func(b player.Backend) error { return b.PlayPause(m.ctx) }))
	case mprisNext:
		cmds = append(cmds, m.cmdBackendExec(func(b player.Backend) error { return b.Next(m.ctx) }))
	case mprisPrev:
		cmds = append(cmds, m.cmdBackendExec(func(b player.Backend) error { return b.Prev(m.ctx) }))
	case mprisSeekDelta:
		targetMs := clampInt64(m.posMs+act.num/1000, 0, maxInt64(0, m.durationMs))
		m.posMs = targetMs
		m.lastSyncAt = time.Now()
		if m.mprisSrv != nil {
			m.mprisSrv.EmitSeeked(targetMs * 1000)
		}
		cmds = append(cmds, m.cmdBackendExec(func(b player.Backend) error { return b.Seek(m.ctx, targetMs) }))
	case mprisSetPos:
		targetMs := clampInt64(act.num/1000, 0, maxInt64(0, m.durationMs))
		m.posMs = targetMs
		m.lastSyncAt = time.Now()
		if m.mprisSrv != nil {
			m.mprisSrv.EmitSeeked(targetMs * 1000)
		}
		cmds = append(cmds, m.cmdBackendExec(func(b player.Backend) error { return b.Seek(m.ctx, targetMs) }))
	case mprisSetShuffle:
		m.shuffle = act.flag
		m.cfg.Playback.Shuffle = m.shuffle
		_ = m.cfg.Save()
		if m.nowURI != "" {
			m.shuffleSynced = true
			cmds = append(cmds, m.cmdApplyShuffle(m.shuffle))
		} else {
			cmds = append(cmds, m.cmdBackendExec(func(b player.Backend) error { return b.SetShuffle(m.ctx, act.flag) }))
		}
		m.syncMPRIS()
	case mprisSetLoop:
		switch act.text {
		case "Track":
			m.repeatMode = 2
		case "Playlist":
			m.repeatMode = 1
		default:
			m.repeatMode = 0
		}
		m.cfg.Playback.RepeatMode = m.repeatMode
		_ = m.cfg.Save()
		mode := m.repeatMode
		cmds = append(cmds, m.cmdBackendExec(func(b player.Backend) error {
			applyRepeatMode(m.ctx, b, mode)
			return nil
		}))
		m.syncMPRIS()
	case mprisSetVolume:
		vol := clamp(int(act.volume*100+0.5), 0, 100)
		m.volume = vol
		m.cfg.Playback.Volume = vol
		_ = m.cfg.Save()
		cmds = append(cmds, m.cmdBackendExec(func(b player.Backend) error { return b.SetVolume(m.ctx, vol) }))
		m.syncMPRIS()
	case mprisQuit:
		if m.coverProto == ProtoKitty {
			clearKittyCover()
		}
		m.CloseBackend()
		return tea.Quit
	}
	return tea.Batch(cmds...)
}

func (m Model) syncMPRIS() {
	if m.mprisSrv == nil {
		return
	}
	status := "Stopped"
	if m.nowName != "" {
		if m.playing {
			status = "Playing"
		} else {
			status = "Paused"
		}
	}
	loop := "None"
	if m.repeatMode == 1 {
		loop = "Playlist"
	} else if m.repeatMode == 2 {
		loop = "Track"
	}
	m.mprisSrv.UpdateState(mpris.State{
		PlaybackStatus: status,
		TrackID:        m.nowURI,
		Title:          m.nowName,
		Artist:         m.nowArtist,
		Album:          m.nowAlbum,
		ArtURL:         m.nowCoverURL,
		LengthUs:       m.durationMs * 1000,
		PositionUs:     m.posMs * 1000,
		LastSync:       m.lastSyncAt,
		Shuffle:        m.shuffle,
		LoopStatus:     loop,
		Volume:         float64(m.volume) / 100.0,
	})
}

func clampInt64(v, lo, hi int64) int64 {
	if v < lo {
		return lo
	}
	if hi > lo && v > hi {
		return hi
	}
	return v
}

func maxInt64(a, b int64) int64 {
	if a > b {
		return a
	}
	return b
}
