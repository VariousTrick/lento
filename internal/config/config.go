package config

import (
	"os"
	"path/filepath"
)

const (
	// OfficialClientID 为 Spotify 桌面与开源客户端（如 librespot）共用的公开 Client ID。
	// 使用此 ID 走 PKCE 登录可直接获得访问内部查询与流媒体播放的权限。
	OfficialClientID = "65b708073fc0480ea92a077233ca87bd"

	// DefaultLoginPort 为本地 OAuth 回调监听端口，实测 5588 可通过 Spotify 校验。
	DefaultLoginPort = 5588

	// DefaultDeviceName 为本机作为 Spotify Connect 设备显示的名称。
	DefaultDeviceName = "lento"
)

// Config 保存 lento 运行所需的目录与播放参数。
type Config struct {
	ConfigDir  string
	CacheDir   string
	DeviceName string
	Bitrate    int
	Language   string
}

// Default 返回基于 XDG 标准目录的默认配置，并确保配置与缓存目录存在。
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

	return &Config{
		ConfigDir:  cfgDir,
		CacheDir:   cacheDir,
		DeviceName: DefaultDeviceName,
		Bitrate:    320,
		Language:   "zh-CN",
	}, nil
}
