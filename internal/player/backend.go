package player

import "context"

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

	// Close 停止并回收底层受管进程与连接资源。
	Close() error
}
