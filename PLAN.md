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

## Step 2：TUI 布局设计与主框架搭建（当前阶段）
- [x] 编写 [UI.md](UI.md) 界面与交互设计规范，并同步 [DESIGN.md](DESIGN.md)
- [x] 实现 `internal/i18n`（`locales/en.json`、`locales/zh-CN.json` + `//go:embed` + 英文回退），支持 `auto | zh-CN | en` 并联动 Spotify `Accept-Language`
- [x] 补齐 `pathfinder` 曲库（`libraryV3`）、点赞歌曲（`fetchLibraryTracks`）、歌单曲目（`fetchPlaylist`）与主页推荐（`home`）接口，过滤播客条目
- [x] 搭建 Bubble Tea 三栏响应式主框架（`internal/ui/`），支持 100ms 进度插值、中英文显示列宽安全截断与 24-bit 半块字符封面渲染（`CGO_ENABLED=0` 静态编译通过）
- [ ] 实机运行 `/tmp/lento` 验证主页卡片、歌单点播、封面渲染与键盘交互体验

## Step 3：视觉增强与收尾打包
- [ ] 接入 24-bit TrueColor 半块字符专辑封面渲染
- [ ] 接入实时高亮滚动歌词与 LRCLIB 兜底
- [ ] 补齐 `README.md`、`DEVELOPMENT.md`、`KEYBINDINGS.md` 与桌面 `.desktop` + `assets/lento.svg` 安装配置
