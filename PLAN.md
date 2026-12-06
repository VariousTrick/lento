# lento 实施路线图 (PLAN.md)

## Step 0：认证与数据链路探针（已完成基础连通性验证）
- [x] 验证官方客户端 `client_id`（`65b708073fc0480ea92a077233ca87bd`）PKCE 登录流程
- [x] 验证 `pathfinder/v2/query`（`profileAttributes`、`searchTracks`）在携带浏览器 `User-Agent` 下无需 `client-token` 即可返回数据
- [x] 验证 `spclient`（`color-lyrics`）返回 `LINE_SYNCED` 原生逐行同步歌词
- [ ] 待补充验证：歌单列表（`libraryV3` / `fetchPlaylist`）、首页推荐（`home` / `browsePage`）与私人电台（`seed_to_playlist`）查询结构

## Step 1：Go 工程初始化与 `PlaybackBackend` 跑通（当前阶段）
- [x] 初始化 `go.mod` 与基础目录骨架（`cmd/lento`、`internal/config`、`internal/auth`、`internal/spotify`、`internal/player`）
- [x] 安装/构建 `go-librespot`（已安装至 `~/.local/bin/go-librespot`）
- [x] 实现受管子进程管理器（随机端口、`Pdeathsig: syscall.SIGTERM` 退出清理、`spotify_token` 凭据注入）
- [x] 实现 `PlaybackBackend` 接口并完成最小无 UI CLI 编译（`go vet ./...` 与 `go build` 通过）
- [x] 实机运行验证 `go-librespot` 复用 Step 0 凭据起播并出声（`audio_backend: pulseaudio` 验证通过）

## Step 2：TUI 布局设计与主框架搭建
- [ ] 实现 `internal/i18n`（`locales/en.json`、`locales/zh-CN.json` + `//go:embed` + 英文回退），支持 `auto | zh-CN | en` 并联动 Spotify `Accept-Language`
- [ ] 细化并确认最终 TUI 交互与页面布局方案（参考现代紧凑卡片/沉浸歌词切换思路）
- [ ] 基于 Bubble Tea + Lip Gloss 实现基础视图切换、按键分发、本地 100ms 进度插值与中英文宽字符安全截断

## Step 3：视觉增强与收尾打包
- [ ] 接入 24-bit TrueColor 半块字符专辑封面渲染
- [ ] 接入实时高亮滚动歌词与 LRCLIB 兜底
- [ ] 补齐 `README.md`、`DEVELOPMENT.md`、`KEYBINDINGS.md` 与桌面 `.desktop` + `assets/lento.svg` 安装配置
