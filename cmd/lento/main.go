package main

import (
	"bufio"
	"context"
	"fmt"
	"net/http"
	_ "net/http/pprof"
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
	if addr := strings.TrimSpace(os.Getenv("LENTO_PPROF")); addr != "" {
		go func() {
			_ = http.ListenAndServe(addr, nil)
		}()
	}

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
	tokenMgr := auth.NewManager(cfg.CacheDir)

	// 仅在完全没有本地缓存凭据时才于进入 TUI 前完成一次浏览器授权。
	if !tokenMgr.HasCachedToken() {
		if _, err := tokenMgr.GetAccessToken(ctx); err != nil {
			return err
		}
	}

	client := spotify.NewClient(queries, resolvedLang, tokenMgr.GetAccessToken)

	if len(os.Args) > 1 && os.Args[1] == "--cli" {
		keyword := "夜曲"
		if len(os.Args) > 2 {
			keyword = strings.Join(os.Args[2:], " ")
		}
		return runCLI(ctx, cfg, tokenMgr, client, keyword)
	}

	// 秒开 TUI 界面，播放引擎交由 Init() 在后台异步拉起，不阻塞首屏渲染。
	m := ui.NewModel(ctx, cfg, tokenMgr, client, msg)
	defer m.CloseBackend()

	p := tea.NewProgram(m, tea.WithAltScreen())
	_, err = p.Run()
	return err
}

func runCLI(ctx context.Context, cfg *config.Config, tokenMgr *auth.Manager, client *spotify.Client, keyword string) error {
	token, err := tokenMgr.GetAccessToken(ctx)
	if err != nil {
		return err
	}
	profile, err := client.GetProfile(ctx)
	if err != nil {
		return err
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
	defer backend.Close()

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
