package auth

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"
)

// Manager 统一管理 OAuth 凭据读取、自动续期、账号缓存与退出登录。
type Manager struct {
	mu       sync.Mutex
	store    *Store
	oauth    *Client
	cacheDir string
	current  *TokenSet
}

// NewManager 创建凭据管理器。
func NewManager(cacheDir string) *Manager {
	return &Manager{
		store:    NewStore(cacheDir),
		oauth:    NewClient(),
		cacheDir: cacheDir,
	}
}

// HasCachedToken 检查本地是否已有未完全失效的凭据（含 refresh_token）。
func (m *Manager) HasCachedToken() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.current != nil && m.current.AccessToken != "" {
		return true
	}
	loaded, err := m.loadInitial()
	if err != nil || loaded == nil {
		return false
	}
	m.current = loaded
	return true
}

// CachedUsername 返回已缓存的 Spotify username，未缓存时返回空字符串。
func (m *Manager) CachedUsername() string {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.current == nil {
		loaded, _ := m.loadInitial()
		m.current = loaded
	}
	if m.current == nil {
		return ""
	}
	return m.current.Username
}

// SaveProfile 将账号 username 与显示名称写入缓存，下次启动免于阻塞等待 GetProfile。
func (m *Manager) SaveProfile(username, displayName string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.current == nil || username == "" {
		return
	}
	if m.current.Username == username && m.current.DisplayName == displayName {
		return
	}
	m.current.Username = username
	m.current.DisplayName = displayName
	_ = m.store.Save(m.current)
}

// GetAccessToken 返回可用的 AccessToken；过期时自动用 RefreshToken 续期，无凭据则触发交互登录。
func (m *Manager) GetAccessToken(ctx context.Context) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	if m.current == nil {
		loaded, err := m.loadInitial()
		if err != nil {
			return "", err
		}
		m.current = loaded
	}

	if m.current != nil && !m.current.IsExpired() {
		return m.current.AccessToken, nil
	}

	if m.current != nil && m.current.RefreshToken != "" {
		refreshed, err := m.oauth.Refresh(ctx, m.current.RefreshToken)
		if err == nil {
			refreshed.Username = m.current.Username
			refreshed.DisplayName = m.current.DisplayName
			m.current = refreshed
			_ = m.store.Save(refreshed)
			return refreshed.AccessToken, nil
		}
	}

	fresh, err := m.oauth.LoginInteractive(ctx, func(url string) {
		fmt.Printf("\n请在浏览器打开以下链接完成授权：\n%s\n\n等待回调...\n", url)
	})
	if err != nil {
		return "", err
	}
	m.current = fresh
	_ = m.store.Save(fresh)
	return fresh.AccessToken, nil
}

// Logout 清除本地缓存的账号凭据。
func (m *Manager) Logout() error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.current = nil
	_ = os.Remove(filepath.Join(m.cacheDir, "step0_token.json"))
	return m.store.Clear()
}

func (m *Manager) loadInitial() (*TokenSet, error) {
	saved, err := m.store.Load()
	if err != nil {
		return nil, err
	}
	if saved != nil {
		return saved, nil
	}

	// 兼容复用 Step 0 探针生成的 token 缓存。
	step0Path := filepath.Join(m.cacheDir, "step0_token.json")
	raw, err := os.ReadFile(step0Path)
	if err != nil {
		return nil, nil
	}
	var tokens TokenSet
	if err := json.Unmarshal(raw, &tokens); err != nil {
		return nil, nil
	}
	if tokens.AccessToken == "" {
		return nil, nil
	}
	_ = m.store.Save(&tokens)
	return &tokens, nil
}
