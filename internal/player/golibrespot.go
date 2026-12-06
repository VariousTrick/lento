package player

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/coder/websocket"
)

// GoLibrespotOptions 配置受管 go-librespot 子进程的启动参数。
type GoLibrespotOptions struct {
	BinaryPath   string
	RuntimeDir   string
	DeviceName   string
	AudioBackend string
	Bitrate      int
	Username     string
	AccessToken  string
	LogWriter    io.Writer
}

// GoLibrespotBackend 通过本地 REST API 控制受管 go-librespot 子进程。
type GoLibrespotBackend struct {
	baseURL    string
	httpClient *http.Client
	cmd        *exec.Cmd
	logBuf     *bytes.Buffer

	closeOnce sync.Once
}

// StartGoLibrespot 启动并等待 go-librespot 子进程进入 playback_ready 状态。
// 子进程绑定随机本地端口，并通过 Pdeathsig 确保父进程退出时自动终止，避免孤儿进程残留。
func StartGoLibrespot(ctx context.Context, opts GoLibrespotOptions) (*GoLibrespotBackend, error) {
	if opts.Username == "" || opts.AccessToken == "" {
		return nil, errors.New("启动 go-librespot 缺少 username 或 access_token")
	}

	binPath := opts.BinaryPath
	if binPath == "" {
		var err error
		binPath, err = exec.LookPath("go-librespot")
		if err != nil {
			return nil, fmt.Errorf("未找到 go-librespot 可执行文件: %w", err)
		}
	}

	port, err := pickFreePort()
	if err != nil {
		return nil, fmt.Errorf("分配本地空闲端口失败: %w", err)
	}

	cfgDir := filepath.Join(opts.RuntimeDir, "go-librespot")
	if err := os.MkdirAll(cfgDir, 0o700); err != nil {
		return nil, err
	}
	if err := writeGoLibrespotConfig(cfgDir, port, opts); err != nil {
		return nil, err
	}

	logBuf := &bytes.Buffer{}
	var outWriter io.Writer = logBuf
	if opts.LogWriter != nil {
		outWriter = io.MultiWriter(logBuf, opts.LogWriter)
	}
	cmd := exec.Command(binPath, "--config_dir", cfgDir)
	cmd.Stdout = outWriter
	cmd.Stderr = outWriter
	// 绑定 Linux 父进程死亡信号，防止主程序崩溃或被 kill -9 时子进程残留占端口。
	cmd.SysProcAttr = &syscall.SysProcAttr{
		Pdeathsig: syscall.SIGTERM,
	}

	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("启动 go-librespot 子进程失败: %w", err)
	}

	backend := &GoLibrespotBackend{
		baseURL:    fmt.Sprintf("http://127.0.0.1:%d", port),
		httpClient: &http.Client{Timeout: 5 * time.Second},
		cmd:        cmd,
		logBuf:     logBuf,
	}

	if err := backend.waitReady(ctx); err != nil {
		_ = backend.Close()
		return nil, fmt.Errorf("go-librespot 就绪超时或异常退出: %w\n输出日志:\n%s", err, logBuf.String())
	}
	return backend, nil
}

// PlayContext 调用 POST /player/play 起播上下文或单曲。
func (b *GoLibrespotBackend) PlayContext(ctx context.Context, contextURI string, offsetTrackURI string) error {
	if contextURI == "" {
		return errors.New("contextURI 不能为空")
	}
	payload := map[string]any{
		"uri": contextURI,
	}
	if offsetTrackURI != "" && offsetTrackURI != contextURI {
		payload["skip_to_uri"] = offsetTrackURI
	}
	return b.postJSON(ctx, "/player/play", payload)
}

// PlayPause 调用 POST /player/playpause 切换播放与暂停。
func (b *GoLibrespotBackend) PlayPause(ctx context.Context) error {
	return b.postJSON(ctx, "/player/playpause", nil)
}

// Next 调用 POST /player/next 切至下一首。
func (b *GoLibrespotBackend) Next(ctx context.Context) error {
	return b.postJSON(ctx, "/player/next", map[string]any{})
}

// SkipTo 调用 POST /player/next 并指定 uri，保留原上下文队列跳播至目标曲目。
func (b *GoLibrespotBackend) SkipTo(ctx context.Context, trackURI string) error {
	if trackURI == "" {
		return errors.New("trackURI 不能为空")
	}
	return b.postJSON(ctx, "/player/next", map[string]any{
		"uri": trackURI,
	})
}

// Prev 调用 POST /player/prev 切至上一首。
func (b *GoLibrespotBackend) Prev(ctx context.Context) error {
	return b.postJSON(ctx, "/player/prev", map[string]any{})
}

// Seek 调用 POST /player/seek 跳转毫秒进度。
func (b *GoLibrespotBackend) Seek(ctx context.Context, positionMs int64) error {
	if positionMs < 0 {
		positionMs = 0
	}
	return b.postJSON(ctx, "/player/seek", map[string]any{
		"position": positionMs,
	})
}

// SetVolume 调用 POST /player/volume 设置音量（0-100）。
func (b *GoLibrespotBackend) SetVolume(ctx context.Context, volume int) error {
	if volume < 0 {
		volume = 0
	}
	if volume > 100 {
		volume = 100
	}
	return b.postJSON(ctx, "/player/volume", map[string]any{
		"volume": volume,
	})
}

// SetShuffle 调用 POST /player/shuffle_context 切换随机播放。
func (b *GoLibrespotBackend) SetShuffle(ctx context.Context, enabled bool) error {
	return b.postJSON(ctx, "/player/shuffle_context", map[string]any{
		"shuffle_context": enabled,
	})
}

// SetRepeat 调用 POST /player/repeat_context 切换列表循环。
func (b *GoLibrespotBackend) SetRepeat(ctx context.Context, enabled bool) error {
	return b.postJSON(ctx, "/player/repeat_context", map[string]any{
		"repeat_context": enabled,
	})
}

// SetRepeatTrack 调用 POST /player/repeat_track 切换单曲循环。
func (b *GoLibrespotBackend) SetRepeatTrack(ctx context.Context, enabled bool) error {
	return b.postJSON(ctx, "/player/repeat_track", map[string]any{
		"repeat_track": enabled,
	})
}

// AddToQueue 调用 POST /player/add_to_queue 将曲目追加到待播队列。
func (b *GoLibrespotBackend) AddToQueue(ctx context.Context, trackURI string) error {
	if trackURI == "" {
		return errors.New("trackURI 不能为空")
	}
	return b.postJSON(ctx, "/player/add_to_queue", map[string]any{
		"uri": trackURI,
	})
}

// GetQueue 调用 GET /player/queue 获取后续待播列表。
func (b *GoLibrespotBackend) GetQueue(ctx context.Context) ([]QueueTrack, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, b.baseURL+"/player/queue", nil)
	if err != nil {
		return nil, err
	}
	resp, err := b.httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusNoContent {
		return nil, nil
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("GET /player/queue 返回 HTTP %d", resp.StatusCode)
	}

	var q struct {
		NextTracks []struct {
			URI      string `json:"uri"`
			Provider string `json:"provider"`
			Track    *struct {
				Name        string   `json:"name"`
				ArtistNames []string `json:"artist_names"`
				AlbumName   string   `json:"album_name"`
				Duration    int64    `json:"duration"`
			} `json:"track"`
		} `json:"next_tracks"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&q); err != nil {
		return nil, err
	}

	out := make([]QueueTrack, 0, len(q.NextTracks))
	for _, entry := range q.NextTracks {
		item := QueueTrack{
			URI:      entry.URI,
			Provider: entry.Provider,
		}
		if entry.Track != nil {
			item.Name = entry.Track.Name
			item.Artist = strings.Join(entry.Track.ArtistNames, ", ")
			item.Album = entry.Track.AlbumName
			item.DurationMs = entry.Track.Duration
		}
		if item.Name == "" {
			item.Name = entry.URI
		}
		out = append(out, item)
	}
	return out, nil
}

// SubscribeEvents 连接 go-librespot 的 /events WebSocket 并转发标准化事件。
func (b *GoLibrespotBackend) SubscribeEvents(ctx context.Context) (<-chan Event, error) {
	wsURL := strings.Replace(b.baseURL, "http://", "ws://", 1) + "/events"
	conn, _, err := websocket.Dial(ctx, wsURL, nil)
	if err != nil {
		return nil, err
	}

	ch := make(chan Event, 32)
	go func() {
		defer close(ch)
		defer conn.Close(websocket.StatusNormalClosure, "")
		for {
			_, raw, err := conn.Read(ctx)
			if err != nil {
				return
			}
			ev, ok := parseGoLibrespotEvent(raw)
			if !ok {
				continue
			}
			select {
			case ch <- ev:
			case <-ctx.Done():
				return
			}
		}
	}()
	return ch, nil
}

func parseGoLibrespotEvent(raw []byte) (Event, bool) {
	var envelope struct {
		Type string          `json:"type"`
		Data json.RawMessage `json:"data"`
	}
	if err := json.Unmarshal(raw, &envelope); err != nil {
		return Event{}, false
	}

	ev := Event{Type: EventType(envelope.Type)}
	switch ev.Type {
	case EventMetadata:
		var d struct {
			ContextURI    string   `json:"context_uri"`
			URI           string   `json:"uri"`
			Name          string   `json:"name"`
			ArtistNames   []string `json:"artist_names"`
			AlbumName     string   `json:"album_name"`
			AlbumCoverURL string   `json:"album_cover_url"`
			Position      int64    `json:"position"`
			Duration      int64    `json:"duration"`
			Codec         string   `json:"codec"`
			Bitrate       int      `json:"bitrate"`
			SampleRate    int      `json:"sample_rate"`
		}
		if err := json.Unmarshal(envelope.Data, &d); err != nil {
			return Event{}, false
		}
		ev.ContextURI = d.ContextURI
		ev.TrackURI = d.URI
		ev.TrackName = d.Name
		ev.Artist = strings.Join(d.ArtistNames, ", ")
		ev.Album = d.AlbumName
		ev.AlbumCoverURL = d.AlbumCoverURL
		ev.PositionMs = d.Position
		ev.DurationMs = d.Duration
		if d.Bitrate > 0 && d.Codec != "" {
			ev.AudioInfo = fmt.Sprintf("%dk · %s · %.1fkHz", d.Bitrate, d.Codec, float64(d.SampleRate)/1000)
		}
		return ev, true
	case EventQueue:
		return ev, true
	case EventPlaying, EventPaused, EventStopped:
		var d struct {
			ContextURI string `json:"context_uri"`
			URI        string `json:"uri"`
		}
		_ = json.Unmarshal(envelope.Data, &d)
		ev.ContextURI = d.ContextURI
		ev.TrackURI = d.URI
		return ev, true
	case EventSeek:
		var d struct {
			URI      string `json:"uri"`
			Position int64  `json:"position"`
			Duration int64  `json:"duration"`
		}
		_ = json.Unmarshal(envelope.Data, &d)
		ev.TrackURI = d.URI
		ev.PositionMs = d.Position
		ev.DurationMs = d.Duration
		return ev, true
	case EventVolume:
		var d struct {
			Value int `json:"value"`
		}
		_ = json.Unmarshal(envelope.Data, &d)
		ev.Volume = d.Value
		return ev, true
	case EventShuffle:
		var d struct {
			Value bool `json:"value"`
		}
		_ = json.Unmarshal(envelope.Data, &d)
		ev.Shuffle = d.Value
		return ev, true
	case EventRepeatContext, EventRepeatTrack:
		var d struct {
			Value bool `json:"value"`
		}
		_ = json.Unmarshal(envelope.Data, &d)
		ev.Repeat = d.Value
		return ev, true
	case EventError:
		var d struct {
			Message string `json:"message"`
		}
		_ = json.Unmarshal(envelope.Data, &d)
		ev.Message = d.Message
		return ev, true
	default:
		return Event{}, false
	}
}

// Close 发送 SIGTERM 并等待受管子进程退出，可安全重复调用。
func (b *GoLibrespotBackend) Close() error {
	var closeErr error
	b.closeOnce.Do(func() {
		if b.cmd == nil || b.cmd.Process == nil {
			return
		}
		_ = b.cmd.Process.Signal(syscall.SIGTERM)

		done := make(chan error, 1)
		go func() {
			done <- b.cmd.Wait()
		}()

		select {
		case <-time.After(3 * time.Second):
			closeErr = b.cmd.Process.Kill()
		case err := <-done:
			// 正常响应 SIGTERM 退出不算错误。
			if err != nil && !strings.Contains(err.Error(), "terminated") {
				closeErr = err
			}
		}
	})
	return closeErr
}

func (b *GoLibrespotBackend) waitReady(ctx context.Context) error {
	deadline := time.Now().Add(15 * time.Second)
	for time.Now().Before(deadline) {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		ready, err := b.checkReady(ctx)
		if err == nil && ready {
			return nil
		}
		time.Sleep(250 * time.Millisecond)
	}
	return errors.New("等待 playback_ready 超时")
}

func (b *GoLibrespotBackend) checkReady(ctx context.Context) (bool, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, b.baseURL+"/", nil)
	if err != nil {
		return false, err
	}
	resp, err := b.httpClient.Do(req)
	if err != nil {
		return false, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return false, fmt.Errorf("status %d", resp.StatusCode)
	}
	var root struct {
		PlaybackReady bool `json:"playback_ready"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&root); err != nil {
		return false, err
	}
	return root.PlaybackReady, nil
}

func (b *GoLibrespotBackend) postJSON(ctx context.Context, path string, payload any) error {
	var bodyReader io.Reader
	if payload != nil {
		raw, err := json.Marshal(payload)
		if err != nil {
			return err
		}
		bodyReader = bytes.NewReader(raw)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, b.baseURL+path, bodyReader)
	if err != nil {
		return err
	}
	if payload != nil {
		req.Header.Set("Content-Type", "application/json")
	}

	resp, err := b.httpClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 300 {
		raw, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("POST %s 返回 HTTP %d: %s", path, resp.StatusCode, string(raw))
	}
	return nil
}

func pickFreePort() (int, error) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return 0, err
	}
	defer ln.Close()
	return ln.Addr().(*net.TCPAddr).Port, nil
}

func writeGoLibrespotConfig(cfgDir string, port int, opts GoLibrespotOptions) error {
	deviceName := opts.DeviceName
	if deviceName == "" {
		deviceName = "lento"
	}
	audioBackend := opts.AudioBackend
	if audioBackend == "" {
		// Linux 桌面多采用 PipeWire/PulseAudio，默认指定 pulseaudio 可避免直接抢占 ALSA 硬件设备导致无声。
		audioBackend = "pulseaudio"
	}
	bitrate := opts.Bitrate
	if bitrate <= 0 {
		bitrate = 320
	}

	// 关闭 zeroconf 并锁定 127.0.0.1，避免局域网广播冲突；启用 metadata 缓存以支持队列读取。
	content := fmt.Sprintf(`device_name: %q
device_type: computer
audio_backend: %q
bitrate: %d
zeroconf_enabled: false
volume_steps: 100
metadata:
  enabled: true
  context_sweep: true
server:
  enabled: true
  address: "127.0.0.1"
  port: %d
credentials:
  type: spotify_token
  spotify_token:
    username: %q
    access_token: %q
`, deviceName, audioBackend, bitrate, port, opts.Username, opts.AccessToken)

	return os.WriteFile(filepath.Join(cfgDir, "config.yml"), []byte(content), 0o600)
}
