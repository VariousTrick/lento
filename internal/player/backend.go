package player

import "context"

// EventType 表示播放后端推送的事件类型。
type EventType string

const (
	EventMetadata      EventType = "metadata"
	EventPlaying       EventType = "playing"
	EventPaused        EventType = "paused"
	EventStopped       EventType = "stopped"
	EventSeek          EventType = "seek"
	EventVolume        EventType = "volume"
	EventShuffle       EventType = "shuffle_context"
	EventRepeatContext EventType = "repeat_context"
	EventError         EventType = "playback_error"
)

// Event 表示播放后端推送的状态变更事件。
type Event struct {
	Type          EventType
	ContextURI    string
	TrackURI      string
	TrackName     string
	Artist        string
	Album         string
	AlbumCoverURL string
	PositionMs    int64
	DurationMs    int64
	Volume        int
	Shuffle       bool
	Repeat        bool
	Message       string
}

// Backend 定义音频播放后端的统一契约，与具体播放引擎（go-librespot / Soloist）解耦。
type Backend interface {
	// PlayContext 按上下文（歌单/专辑/电台）起播，并可选指定起始单曲 URI。
	// 若仅播放单曲，可将 contextURI 设为该单曲 URI，offsetTrackURI 留空。
	PlayContext(ctx context.Context, contextURI string, offsetTrackURI string) error

	// PlayPause 切换播放与暂停状态。
	PlayPause(ctx context.Context) error

	// Next 跳至下一首。
	Next(ctx context.Context) error

	// Prev 跳至上一首或重播当前曲目。
	Prev(ctx context.Context) error

	// Seek 跳转到指定毫秒位置。
	Seek(ctx context.Context, positionMs int64) error

	// SetVolume 设置音量（0-100）。
	SetVolume(ctx context.Context, volume int) error

	// SubscribeEvents 订阅播放状态与元数据实时事件流，ctx 取消时关闭通道。
	SubscribeEvents(ctx context.Context) (<-chan Event, error)

	// Close 停止并回收底层受管进程与连接资源。
	Close() error
}
