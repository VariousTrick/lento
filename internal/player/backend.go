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
	EventRepeatTrack   EventType = "repeat_track"
	EventQueue         EventType = "queue"
	EventError         EventType = "playback_error"
)

// QueueTrack 表示待播队列中的单首曲目信息。
type QueueTrack struct {
	URI        string
	Name       string
	Artist     string
	Album      string
	DurationMs int64
	Provider   string
}

// Event 表示播放后端推送的状态变更事件。
type Event struct {
	Type          EventType
	ContextURI    string
	TrackURI      string
	TrackName     string
	Artist        string
	Album         string
	AlbumCoverURL string
	AudioInfo     string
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

	// SkipTo 跳播至当前上下文队列中指定的曲目 URI（保留原队列上下文）。
	SkipTo(ctx context.Context, trackURI string) error

	// Prev 跳至上一首或重播当前曲目。
	Prev(ctx context.Context) error

	// Seek 跳转到指定毫秒位置。
	Seek(ctx context.Context, positionMs int64) error

	// SetVolume 设置音量（0-100）。
	SetVolume(ctx context.Context, volume int) error

	// SetShuffle 切换上下文随机播放开关。
	SetShuffle(ctx context.Context, enabled bool) error

	// SetRepeat 切换上下文循环播放开关。
	SetRepeat(ctx context.Context, enabled bool) error

	// SetRepeatTrack 切换单曲循环播放开关。
	SetRepeatTrack(ctx context.Context, enabled bool) error

	// AddToQueue 将指定曲目 URI 追加到待播队列。
	AddToQueue(ctx context.Context, trackURI string) error

	// GetQueue 获取当前待播队列。
	GetQueue(ctx context.Context) ([]QueueTrack, error)

	// SubscribeEvents 订阅播放状态与元数据实时事件流，ctx 取消时关闭通道。
	SubscribeEvents(ctx context.Context) (<-chan Event, error)

	// Close 停止并回收底层受管进程与连接资源。
	Close() error
}
