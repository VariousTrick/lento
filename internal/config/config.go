package config

import (
	"bytes"
	"os"
	"path/filepath"

	"github.com/BurntSushi/toml"
)

const (
	// OfficialClientID 为 Spotify 桌面与开源客户端（如 librespot）共用的公开 Client ID。
	OfficialClientID = "65b708073fc0480ea92a077233ca87bd"

	// DefaultLoginPort 为本地 OAuth 回调监听端口，实测 5588 可通过 Spotify 校验。
	DefaultLoginPort = 5588

	// DefaultDeviceName 为本机作为 Spotify Connect 设备显示的名称。
	DefaultDeviceName = "lento"
)

// Keybindings 保存可自定义的终端快捷键映射。
type Keybindings struct {
	Search      string `toml:"search"`
	PlayPause   string `toml:"play_pause"`
	Next        string `toml:"next"`
	Prev        string `toml:"prev"`
	ToggleLeft  string `toml:"toggle_left"`
	ToggleRight string `toml:"toggle_right"`
	Quit        string `toml:"quit"`
}

// PlaybackState 记忆用户上次退出时的播放模式与音量偏好。
type PlaybackState struct {
	Shuffle    bool `toml:"shuffle"`
	RepeatMode int  `toml:"repeat_mode"`
	Volume     int  `toml:"volume"`
}

// Config 保存 lento 运行所需的目录、播放参数、封面模式与快捷键。
type Config struct {
	ConfigDir    string        `toml:"-"`
	CacheDir     string        `toml:"-"`
	DeviceName   string        `toml:"device_name"`
	Bitrate      int           `toml:"bitrate"`
	AudioBackend string        `toml:"audio_backend"`
	CoverMode      string        `toml:"cover_mode"`
	Language       string        `toml:"language"`
	ShowTrackLiked  bool          `toml:"show_track_liked"`
	LyricsBg        string        `toml:"lyrics_bg"`
	LyricsBgBlur    int           `toml:"lyrics_bg_blur"`
	LyricsPrevLines int           `toml:"lyrics_prev_lines"`
	LyricsNextLines int           `toml:"lyrics_next_lines"`
	Playback        PlaybackState `toml:"playback"`
	Keys         Keybindings   `toml:"keybindings"`
}

// Default 返回基于 XDG 标准目录的默认配置，若 config.toml 存在则合并覆盖。
func Default() (*Config, error) {
	userCfg, err := os.UserConfigDir()
	if err != nil {
		return nil, err
	}
	userCache, err := os.UserCacheDir()
	if err != nil {
		return nil, err
	}

	cfgDir := filepath.Join(userCfg, "lento")
	cacheDir := filepath.Join(userCache, "lento")
	if err := os.MkdirAll(cfgDir, 0o700); err != nil {
		return nil, err
	}
	if err := os.MkdirAll(cacheDir, 0o700); err != nil {
		return nil, err
	}

	cfg := &Config{
		ConfigDir:    cfgDir,
		CacheDir:     cacheDir,
		DeviceName:   DefaultDeviceName,
		Bitrate:      320,
		AudioBackend: "pulseaudio",
		CoverMode:       "auto",
		Language:        "auto",
		LyricsBg:        "artist",
		LyricsBgBlur:    6,
		LyricsPrevLines: 1,
		LyricsNextLines: 2,
		Playback: PlaybackState{
			Shuffle:    false,
			RepeatMode: 0,
			Volume:     100,
		},
		Keys: Keybindings{
			Search:      "ctrl+f",
			PlayPause:   " ",
			Next:        "n",
			Prev:        "p",
			ToggleLeft:  "[",
			ToggleRight: "]",
			Quit:        "q",
		},
	}

	cfgPath := filepath.Join(cfgDir, "config.toml")
	raw, err := os.ReadFile(cfgPath)
	if os.IsNotExist(err) {
		return cfg, nil
	}
	if err != nil {
		return nil, err
	}
	if _, err := toml.Decode(string(raw), cfg); err != nil {
		return nil, err
	}
	cfg.normalize()
	return cfg, nil
}

// Save 将当前配置原子写入 ~/.config/lento/config.toml。
func (c *Config) Save() error {
	c.normalize()
	var buf bytes.Buffer
	if err := toml.NewEncoder(&buf).Encode(c); err != nil {
		return err
	}
	cfgPath := filepath.Join(c.ConfigDir, "config.toml")
	tmpPath := cfgPath + ".tmp"
	if err := os.WriteFile(tmpPath, buf.Bytes(), 0o600); err != nil {
		return err
	}
	return os.Rename(tmpPath, cfgPath)
}

func (c *Config) normalize() {
	if c.DeviceName == "" {
		c.DeviceName = DefaultDeviceName
	}
	if c.Bitrate != 96 && c.Bitrate != 160 && c.Bitrate != 320 {
		c.Bitrate = 320
	}
	if c.AudioBackend != "pulseaudio" && c.AudioBackend != "alsa" {
		c.AudioBackend = "pulseaudio"
	}
	if c.CoverMode != "auto" && c.CoverMode != "kitty" && c.CoverMode != "sixel" && c.CoverMode != "halfblock" {
		c.CoverMode = "auto"
	}
	if c.Language == "" {
		c.Language = "auto"
	}
	if c.LyricsBg != "artist" && c.LyricsBg != "cover" && c.LyricsBg != "off" {
		c.LyricsBg = "artist"
	}
	if c.LyricsBgBlur < 0 {
		c.LyricsBgBlur = 0
	} else if c.LyricsBgBlur > 10 {
		c.LyricsBgBlur = 10
	}
	if c.LyricsPrevLines < 0 {
		c.LyricsPrevLines = 0
	} else if c.LyricsPrevLines > 10 {
		c.LyricsPrevLines = 10
	}
	if c.LyricsNextLines < 0 {
		c.LyricsNextLines = 0
	} else if c.LyricsNextLines > 10 {
		c.LyricsNextLines = 10
	}
	if c.Playback.Volume < 0 || c.Playback.Volume > 100 {
		c.Playback.Volume = 100
	}
	if c.Playback.RepeatMode < 0 || c.Playback.RepeatMode > 2 {
		c.Playback.RepeatMode = 0
	}
	if c.Keys.Search == "" {
		c.Keys.Search = "ctrl+f"
	}
	if c.Keys.PlayPause == "" {
		c.Keys.PlayPause = " "
	}
	if c.Keys.Next == "" {
		c.Keys.Next = "n"
	}
	if c.Keys.Prev == "" {
		c.Keys.Prev = "p"
	}
	if c.Keys.ToggleLeft == "" {
		c.Keys.ToggleLeft = "["
	}
	if c.Keys.ToggleRight == "" {
		c.Keys.ToggleRight = "]"
	}
	if c.Keys.Quit == "" {
		c.Keys.Quit = "q"
	}
}
