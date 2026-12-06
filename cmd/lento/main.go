package main

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"

	"lento/internal/auth"
	"lento/internal/config"
	"lento/internal/player"
	"lento/internal/spotify"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintf(os.Stderr, "错误: %v\n", err)
		os.Exit(1)
	}
}

func run() error {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	cfg, err := config.Default()
	if err != nil {
		return err
	}
	queries, err := config.LoadQueries(cfg.ConfigDir)
	if err != nil {
		return err
	}

	tokenMgr := newTokenManager(cfg.CacheDir)
	token, err := tokenMgr.GetAccessToken(ctx)
	if err != nil {
		return err
	}

	client := spotify.NewClient(queries, cfg.Language, tokenMgr.GetAccessToken)
	profile, err := client.GetProfile(ctx)
	if err != nil {
		return fmt.Errorf("获取账号信息失败: %w", err)
	}
	fmt.Printf("已登录账号: %s (%s)\n", profile.Name, profile.Username)

	keyword := "夜曲"
	if len(os.Args) > 1 && strings.TrimSpace(os.Args[1]) != "" {
		keyword = strings.Join(os.Args[1:], " ")
	}
	tracks, err := client.SearchTracks(ctx, keyword, 5)
	if err != nil {
		return fmt.Errorf("搜索失败: %w", err)
	}
	if len(tracks) == 0 {
		return fmt.Errorf("未搜索到与 %q 相关的歌曲", keyword)
	}

	target := tracks[0]
	fmt.Printf("准备播放: %s - %s (%s)\n", target.Name, target.Artist, target.URI)

	lines, synced, lyrErr := client.GetLyrics(ctx, target.ID)
	if lyrErr != nil {
		fmt.Printf("歌词拉取失败（不影响播放）: %v\n", lyrErr)
	} else if len(lines) > 0 {
		fmt.Printf("已加载歌词 (%d 行, synced=%v), 前 3 行:\n", len(lines), synced)
		for i := 0; i < len(lines) && i < 3; i++ {
			fmt.Printf("  [%dms] %s\n", lines[i].StartMs, lines[i].Words)
		}
	}

	fmt.Println("正在启动受管 go-librespot 播放引擎 (audio_backend=pulseaudio)...")
	logFile, _ := os.OpenFile(filepath.Join(cfg.CacheDir, "go-librespot.log"), os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if logFile != nil {
		defer logFile.Close()
	}
	backend, err := player.StartGoLibrespot(ctx, player.GoLibrespotOptions{
		RuntimeDir:   cfg.CacheDir,
		DeviceName:   cfg.DeviceName,
		AudioBackend: "pulseaudio",
		Bitrate:      cfg.Bitrate,
		Username:     profile.Username,
		AccessToken:  token,
		LogWriter:    logFile,
	})
	if err != nil {
		return err
	}
	defer func() {
		fmt.Println("\n正在关闭 go-librespot 子进程...")
		_ = backend.Close()
	}()

	if err := backend.PlayContext(ctx, target.URI, ""); err != nil {
		return fmt.Errorf("触发播放失败: %w", err)
	}
	fmt.Println("播放指令已下发！按 Enter 或 Ctrl+C 停止并退出...")

	done := make(chan struct{})
	go func() {
		_, _ = bufio.NewReader(os.Stdin).ReadString('\n')
		close(done)
	}()

	select {
	case <-ctx.Done():
	case <-done:
	}
	return nil
}

// tokenManager 负责凭据加载、自动续期与交互式登录兜底。
type tokenManager struct {
	store    *auth.Store
	oauth    *auth.Client
	cacheDir string
	current  *auth.TokenSet
}

func newTokenManager(cacheDir string) *tokenManager {
	return &tokenManager{
		store:    auth.NewStore(cacheDir),
		oauth:    auth.NewClient(),
		cacheDir: cacheDir,
	}
}

func (m *tokenManager) GetAccessToken(ctx context.Context) (string, error) {
	if m.current != nil && !m.current.IsExpired() {
		return m.current.AccessToken, nil
	}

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

func (m *tokenManager) loadInitial() (*auth.TokenSet, error) {
	saved, err := m.store.Load()
	if err != nil {
		return nil, err
	}
	if saved != nil {
		return saved, nil
	}

	// 兼容复用 Step 0 探针生成的 token 缓存，避免重复登录。
	step0Path := filepath.Join(m.cacheDir, "step0_token.json")
	raw, err := os.ReadFile(step0Path)
	if err != nil {
		return nil, nil
	}
	var tokens auth.TokenSet
	if err := json.Unmarshal(raw, &tokens); err != nil {
		return nil, nil
	}
	if tokens.AccessToken == "" {
		return nil, nil
	}
	_ = m.store.Save(&tokens)
	return &tokens, nil
}
