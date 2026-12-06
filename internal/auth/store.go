package auth

import (
	"encoding/json"
	"os"
	"path/filepath"
	"time"
)

// TokenSet 保存 Spotify OAuth2 授权凭据、过期时间戳与缓存的账号信息。
type TokenSet struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
	TokenType    string `json:"token_type"`
	Scope        string `json:"scope"`
	ExpiresIn    int64  `json:"expires_in"`
	ExpiresAt    int64  `json:"expires_at"`
	Username     string `json:"username,omitempty"`
	DisplayName  string `json:"display_name,omitempty"`
}

// Clear 删除本地持久化凭据文件，用于退出登录或切换账号。
func (s *Store) Clear() error {
	err := os.Remove(s.path)
	if os.IsNotExist(err) {
		return nil
	}
	return err
}

// IsExpired 判断 AccessToken 是否已过期或将在 60 秒内过期，提前预留续期缓冲。
func (t *TokenSet) IsExpired() bool {
	if t == nil || t.AccessToken == "" {
		return true
	}
	if t.ExpiresAt <= 0 {
		return false
	}
	return time.Now().Unix() >= t.ExpiresAt-60
}

// Store 负责将 TokenSet 以 0600 权限原子持久化到本地缓存目录。
type Store struct {
	path string
}

// NewStore 创建凭据存储实例，默认落盘路径为 <cacheDir>/credentials.json。
func NewStore(cacheDir string) *Store {
	return &Store{
		path: filepath.Join(cacheDir, "credentials.json"),
	}
}

// Load 读取已保存的凭据；文件不存在时返回 (nil, nil)。
func (s *Store) Load() (*TokenSet, error) {
	raw, err := os.ReadFile(s.path)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}

	var tokens TokenSet
	if err := json.Unmarshal(raw, &tokens); err != nil {
		return nil, err
	}
	if tokens.AccessToken == "" {
		return nil, nil
	}
	return &tokens, nil
}

// Save 使用临时文件 + 重命名方式原子写入凭据，防止异常中断损坏文件。
func (s *Store) Save(tokens *TokenSet) error {
	if tokens == nil {
		return nil
	}
	if tokens.ExpiresAt == 0 && tokens.ExpiresIn > 0 {
		tokens.ExpiresAt = time.Now().Unix() + tokens.ExpiresIn
	}

	raw, err := json.MarshalIndent(tokens, "", "  ")
	if err != nil {
		return err
	}

	tmpPath := s.path + ".tmp"
	if err := os.WriteFile(tmpPath, raw, 0o600); err != nil {
		return err
	}
	return os.Rename(tmpPath, s.path)
}
