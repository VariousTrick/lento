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

	tea "github.com/charmbracelet/bubbletea"

	"lento/internal/auth"
	"lento/internal/config"
	"lento/internal/i18n"
	"lento/internal/player"
	"lento/internal/spotify"
	"lento/internal/ui"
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

	msg, resolvedLang := i18n.Load(cfg.Language)
	tokenMgr := newTokenManager(cfg.CacheDir)
	token, err := tokenMgr.GetAccessToken(ctx)
	if err != nil {
		return err
	}

	client := spotify.NewClient(queries, resolvedLang, tokenMgr.GetAccessToken)
	profile, err := client.GetProfile(ctx)
	if err != nil {
		return fmt.Errorf("获取账号信息失败: %w", err)
	}

	logFile, _ := os.OpenFile(filepath.Join(cfg.CacheDir, "go-librespot.log"), os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if logFile != nil {
		defer logFile.Close()
	}

	backend, err := player.StartGoLibrespot(ctx, player.GoLibrespotOptions{
		RuntimeDir:   cfg.CacheDir,
		DeviceName:   cfg.DeviceName,
		AudioBackend: cfg.AudioBackend,
		Bitrate:      cfg.Bitrate,
		Username:     profile.Username,
		AccessToken:  token,
		LogWriter:    logFile,
	})
	if err != nil {
		return err
	}
	defer func() {
		_ = backend.Close()
	}()

	if len(os.Args) > 1 && os.Args[1] == "--cli" {
		keyword := "夜曲"
		if len(os.Args) > 2 {
			keyword = strings.Join(os.Args[2:], " ")
		}
		return runCLI(ctx, client, backend, keyword)
	}

	events, err := backend.SubscribeEvents(ctx)
	if err != nil {
		return fmt.Errorf("订阅播放事件失败: %w", err)
	}

	m := ui.NewModel(ctx, cfg, client, backend, events, msg)
	p := tea.NewProgram(m, tea.WithAltScreen(), tea.WithMouseCellMotion())
	_, err = p.Run()
	return err
}

func runCLI(ctx context.Context, client *spotify.Client, backend player.Backend, keyword string) error {
	tracks, err := client.SearchTracks(ctx, keyword, 5)
	if err != nil {
		return err
	}
	if len(tracks) == 0 {
		return fmt.Errorf("未搜索到与 %q 相关的歌曲", keyword)
	}
	target := tracks[0]
	fmt.Printf("正在播放: %s - %s (%s)\n", target.Name, target.Artist, target.URI)
	if err := backend.PlayContext(ctx, target.URI, ""); err != nil {
		return err
	}
	fmt.Println("按 Enter 停止并退出...")
	_, _ = bufio.NewReader(os.Stdin).ReadString('\n')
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
