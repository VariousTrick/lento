package mpris

import (
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/godbus/dbus/v5"
	"github.com/godbus/dbus/v5/introspect"
)

const (
	busName    = "org.mpris.MediaPlayer2.lento"
	objectPath = dbus.ObjectPath("/org/mpris/MediaPlayer2")
	rootIface  = "org.mpris.MediaPlayer2"
	playIface  = "org.mpris.MediaPlayer2.Player"
	propsIface = "org.freedesktop.DBus.Properties"
)

// State 表示通过 MPRIS2 对外暴露的当前播放元数据与状态。
type State struct {
	PlaybackStatus string // "Playing" | "Paused" | "Stopped"
	TrackID        string // 例如 "spotify:track:xxx"
	Title          string
	Artist         string
	Album          string
	ArtURL         string
	LengthUs       int64
	PositionUs     int64
	LastSync       time.Time
	Shuffle        bool
	LoopStatus     string // "None" | "Track" | "Playlist"
	Volume         float64
}

// Handlers 定义桌面媒体控件触发操作时回调到播放器主控的钩子。
type Handlers struct {
	Play          func()
	Pause         func()
	PlayPause     func()
	Stop          func()
	Next          func()
	Previous      func()
	Seek          func(offsetUs int64)
	SetPosition   func(posUs int64)
	SetShuffle    func(enabled bool)
	SetLoopStatus func(status string)
	SetVolume     func(vol float64)
	Quit          func()
}

// Server 维护 D-Bus Session 连接并响应桌面媒体中心、媒体键与 playerctl 请求。
type Server struct {
	conn     *dbus.Conn
	handlers Handlers

	mu    sync.RWMutex
	state State
}

// Start 在 Session D-Bus 上注册 org.mpris.MediaPlayer2.lento 服务。
// 若当前环境无 D-Bus 会话，返回错误供上层静默忽略，不影响终端播放。
func Start(h Handlers) (*Server, error) {
	conn, err := dbus.SessionBus()
	if err != nil {
		return nil, err
	}

	reply, err := conn.RequestName(busName, dbus.NameFlagDoNotQueue)
	if err != nil {
		_ = conn.Close()
		return nil, err
	}
	if reply != dbus.RequestNameReplyPrimaryOwner {
		_ = conn.Close()
		return nil, fmt.Errorf("mpris 名称 %s 已被占用", busName)
	}

	s := &Server{
		conn:     conn,
		handlers: h,
		state: State{
			PlaybackStatus: "Stopped",
			LoopStatus:     "None",
			Volume:         1.0,
		},
	}

	root := rootHandler{srv: s}
	player := playerHandler{srv: s}
	props := propsHandler{srv: s}

	if err := conn.Export(root, objectPath, rootIface); err != nil {
		_ = conn.Close()
		return nil, err
	}
	if err := conn.ExportWithMap(player, map[string]string{"SeekOffset": "Seek"}, objectPath, playIface); err != nil {
		_ = conn.Close()
		return nil, err
	}
	if err := conn.Export(props, objectPath, propsIface); err != nil {
		_ = conn.Close()
		return nil, err
	}
	if err := conn.Export(introspect.Introspectable(introspectXML), objectPath, "org.freedesktop.DBus.Introspectable"); err != nil {
		_ = conn.Close()
		return nil, err
	}

	return s, nil
}

// Close 释放 D-Bus 名称与连接。
func (s *Server) Close() {
	if s == nil || s.conn == nil {
		return
	}
	_, _ = s.conn.ReleaseName(busName)
	_ = s.conn.Close()
	s.conn = nil
}

// UpdateState 更新内部状态并向 D-Bus 发送 PropertiesChanged 信号。
func (s *Server) UpdateState(next State) {
	if s == nil || s.conn == nil {
		return
	}
	s.mu.Lock()
	prev := s.state
	s.state = next
	s.mu.Unlock()

	changed := make(map[string]dbus.Variant)
	if prev.PlaybackStatus != next.PlaybackStatus {
		changed["PlaybackStatus"] = dbus.MakeVariant(next.PlaybackStatus)
	}
	if prev.LoopStatus != next.LoopStatus {
		changed["LoopStatus"] = dbus.MakeVariant(next.LoopStatus)
	}
	if prev.Shuffle != next.Shuffle {
		changed["Shuffle"] = dbus.MakeVariant(next.Shuffle)
	}
	if prev.Volume != next.Volume {
		changed["Volume"] = dbus.MakeVariant(next.Volume)
	}
	if prev.TrackID != next.TrackID || prev.Title != next.Title || prev.Artist != next.Artist ||
		prev.Album != next.Album || prev.ArtURL != next.ArtURL || prev.LengthUs != next.LengthUs {
		changed["Metadata"] = dbus.MakeVariant(buildMetadata(next))
	}

	if len(changed) > 0 {
		_ = s.conn.Emit(objectPath, propsIface+".PropertiesChanged", playIface, changed, []string{})
	}
}

// EmitSeeked 在进度跳转后发送 Seeked D-Bus 信号，通知桌面控件即时刷新进度条。
func (s *Server) EmitSeeked(posUs int64) {
	if s == nil || s.conn == nil {
		return
	}
	_ = s.conn.Emit(objectPath, playIface+".Seeked", posUs)
}

func (s *Server) currentPositionUs() int64 {
	s.mu.RLock()
	st := s.state
	s.mu.RUnlock()

	pos := st.PositionUs
	if st.PlaybackStatus == "Playing" && !st.LastSync.IsZero() {
		pos += time.Since(st.LastSync).Microseconds()
		if st.LengthUs > 0 && pos > st.LengthUs {
			pos = st.LengthUs
		}
	}
	if pos < 0 {
		return 0
	}
	return pos
}

func buildMetadata(st State) map[string]dbus.Variant {
	trackPath := dbus.ObjectPath("/org/mpris/MediaPlayer2/TrackList/NoTrack")
	if st.TrackID != "" {
		clean := strings.ReplaceAll(strings.TrimPrefix(st.TrackID, "spotify:track:"), ":", "_")
		clean = strings.Map(func(r rune) rune {
			if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '_' {
				return r
			}
			return '_'
		}, clean)
		if clean != "" {
			trackPath = dbus.ObjectPath("/org/mpris/MediaPlayer2/track/" + clean)
		}
	}

	meta := map[string]dbus.Variant{
		"mpris:trackid": dbus.MakeVariant(trackPath),
	}
	if st.LengthUs > 0 {
		meta["mpris:length"] = dbus.MakeVariant(st.LengthUs)
	}
	if st.Title != "" {
		meta["xesam:title"] = dbus.MakeVariant(st.Title)
	}
	if st.Artist != "" {
		meta["xesam:artist"] = dbus.MakeVariant([]string{st.Artist})
	}
	if st.Album != "" {
		meta["xesam:album"] = dbus.MakeVariant(st.Album)
	}
	if st.ArtURL != "" {
		meta["mpris:artUrl"] = dbus.MakeVariant(st.ArtURL)
	}
	return meta
}

type rootHandler struct{ srv *Server }

func (r rootHandler) Raise() *dbus.Error { return nil }
func (r rootHandler) Quit() *dbus.Error {
	if r.srv.handlers.Quit != nil {
		r.srv.handlers.Quit()
	}
	return nil
}

type playerHandler struct{ srv *Server }

func (p playerHandler) Next() *dbus.Error {
	if p.srv.handlers.Next != nil {
		p.srv.handlers.Next()
	}
	return nil
}

func (p playerHandler) Previous() *dbus.Error {
	if p.srv.handlers.Previous != nil {
		p.srv.handlers.Previous()
	}
	return nil
}

func (p playerHandler) Pause() *dbus.Error {
	if p.srv.handlers.Pause != nil {
		p.srv.handlers.Pause()
	}
	return nil
}

func (p playerHandler) PlayPause() *dbus.Error {
	if p.srv.handlers.PlayPause != nil {
		p.srv.handlers.PlayPause()
	}
	return nil
}

func (p playerHandler) Stop() *dbus.Error {
	if p.srv.handlers.Stop != nil {
		p.srv.handlers.Stop()
	}
	return nil
}

func (p playerHandler) Play() *dbus.Error {
	if p.srv.handlers.Play != nil {
		p.srv.handlers.Play()
	}
	return nil
}

func (p playerHandler) SeekOffset(offset int64) *dbus.Error {
	if p.srv.handlers.Seek != nil {
		p.srv.handlers.Seek(offset)
	}
	return nil
}

func (p playerHandler) SetPosition(_ dbus.ObjectPath, position int64) *dbus.Error {
	if p.srv.handlers.SetPosition != nil {
		p.srv.handlers.SetPosition(position)
	}
	return nil
}

func (p playerHandler) OpenUri(_ string) *dbus.Error { return nil }

type propsHandler struct{ srv *Server }

func (p propsHandler) Get(iface, prop string) (dbus.Variant, *dbus.Error) {
	all, err := p.GetAll(iface)
	if err != nil {
		return dbus.Variant{}, err
	}
	v, ok := all[prop]
	if !ok {
		return dbus.Variant{}, dbus.MakeFailedError(fmt.Errorf("unknown property %s.%s", iface, prop))
	}
	return v, nil
}

func (p propsHandler) GetAll(iface string) (map[string]dbus.Variant, *dbus.Error) {
	switch iface {
	case rootIface:
		return map[string]dbus.Variant{
			"CanQuit":             dbus.MakeVariant(true),
			"CanRaise":            dbus.MakeVariant(false),
			"HasTrackList":        dbus.MakeVariant(false),
			"Identity":            dbus.MakeVariant("lento"),
			"DesktopEntry":        dbus.MakeVariant("lento"),
			"SupportedUriSchemes": dbus.MakeVariant([]string{"spotify"}),
			"SupportedMimeTypes":  dbus.MakeVariant([]string{}),
		}, nil
	case playIface:
		p.srv.mu.RLock()
		st := p.srv.state
		p.srv.mu.RUnlock()
		return map[string]dbus.Variant{
			"PlaybackStatus": dbus.MakeVariant(st.PlaybackStatus),
			"LoopStatus":     dbus.MakeVariant(st.LoopStatus),
			"Rate":           dbus.MakeVariant(1.0),
			"Shuffle":        dbus.MakeVariant(st.Shuffle),
			"Metadata":       dbus.MakeVariant(buildMetadata(st)),
			"Volume":         dbus.MakeVariant(st.Volume),
			"Position":       dbus.MakeVariant(p.srv.currentPositionUs()),
			"MinimumRate":    dbus.MakeVariant(1.0),
			"MaximumRate":    dbus.MakeVariant(1.0),
			"CanGoNext":      dbus.MakeVariant(true),
			"CanGoPrevious":  dbus.MakeVariant(true),
			"CanPlay":        dbus.MakeVariant(true),
			"CanPause":       dbus.MakeVariant(true),
			"CanSeek":        dbus.MakeVariant(true),
			"CanControl":     dbus.MakeVariant(true),
		}, nil
	}
	return map[string]dbus.Variant{}, nil
}

func (p propsHandler) Set(iface, prop string, value dbus.Variant) *dbus.Error {
	if iface != playIface {
		return nil
	}
	switch prop {
	case "Shuffle":
		if v, ok := value.Value().(bool); ok && p.srv.handlers.SetShuffle != nil {
			p.srv.handlers.SetShuffle(v)
		}
	case "LoopStatus":
		if v, ok := value.Value().(string); ok && p.srv.handlers.SetLoopStatus != nil {
			p.srv.handlers.SetLoopStatus(v)
		}
	case "Volume":
		if v, ok := value.Value().(float64); ok && p.srv.handlers.SetVolume != nil {
			p.srv.handlers.SetVolume(v)
		}
	}
	return nil
}

const introspectXML = `
<node>
  <interface name="org.mpris.MediaPlayer2">
    <method name="Raise"/>
    <method name="Quit"/>
    <property name="CanQuit" type="b" access="read"/>
    <property name="CanRaise" type="b" access="read"/>
    <property name="HasTrackList" type="b" access="read"/>
    <property name="Identity" type="s" access="read"/>
    <property name="DesktopEntry" type="s" access="read"/>
    <property name="SupportedUriSchemes" type="as" access="read"/>
    <property name="SupportedMimeTypes" type="as" access="read"/>
  </interface>
  <interface name="org.mpris.MediaPlayer2.Player">
    <method name="Next"/>
    <method name="Previous"/>
    <method name="Pause"/>
    <method name="PlayPause"/>
    <method name="Stop"/>
    <method name="Play"/>
    <method name="Seek"><arg direction="in" name="Offset" type="x"/></method>
    <method name="SetPosition">
      <arg direction="in" name="TrackId" type="o"/>
      <arg direction="in" name="Position" type="x"/>
    </method>
    <method name="OpenUri"><arg direction="in" name="Uri" type="s"/></method>
    <signal name="Seeked"><arg name="Position" type="x"/></signal>
    <property name="PlaybackStatus" type="s" access="read"/>
    <property name="LoopStatus" type="s" access="readwrite"/>
    <property name="Rate" type="d" access="readwrite"/>
    <property name="Shuffle" type="b" access="readwrite"/>
    <property name="Metadata" type="a{sv}" access="read"/>
    <property name="Volume" type="d" access="readwrite"/>
    <property name="Position" type="x" access="read"/>
    <property name="MinimumRate" type="d" access="read"/>
    <property name="MaximumRate" type="d" access="read"/>
    <property name="CanGoNext" type="b" access="read"/>
    <property name="CanGoPrevious" type="b" access="read"/>
    <property name="CanPlay" type="b" access="read"/>
    <property name="CanPause" type="b" access="read"/>
    <property name="CanSeek" type="b" access="read"/>
    <property name="CanControl" type="b" access="read"/>
  </interface>
  <interface name="org.freedesktop.DBus.Properties">
    <method name="Get">
      <arg direction="in" name="interface" type="s"/>
      <arg direction="in" name="propname" type="s"/>
      <arg direction="out" name="value" type="v"/>
    </method>
    <method name="GetAll">
      <arg direction="in" name="interface" type="s"/>
      <arg direction="out" name="props" type="a{sv}"/>
    </method>
    <method name="Set">
      <arg direction="in" name="interface" type="s"/>
      <arg direction="in" name="propname" type="s"/>
      <arg direction="in" name="value" type="v"/>
    </method>
    <signal name="PropertiesChanged">
      <arg name="interface" type="s"/>
      <arg name="changed_properties" type="a{sv}"/>
      <arg name="invalidated_properties" type="as"/>
    </signal>
  </interface>
</node>
`
