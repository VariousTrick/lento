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

## Step 2：TUI 布局设计与主框架搭建（已完成基础开发，待实机交互验收）
- [x] 编写 [UI.md](UI.md) 界面与交互设计规范，并同步 [DESIGN.md](DESIGN.md)
- [x] 实现 `internal/i18n`（`locales/en.json`、`locales/zh-CN.json` + `//go:embed` + 英文回退），支持 `auto | zh-CN | en` 并联动 Spotify `Accept-Language`
- [x] 补齐 `pathfinder` 曲库（`libraryV3`）、点赞歌曲（`fetchLibraryTracks`）、歌单/专辑曲目、主页真实描述与无限分页加载
- [x] 实现 Kitty / Sixel / HalfBlock 三模式专辑封面渲染（`cover.go` / `cover_kitty.go` / `cover_sixel.go`）
- [x] 重构透明顶/底栏（去遮罩）、无框滚动主页、队列视图、右栏 `Next Up` 预览、鼠标交互、`Ctrl+F`+`/` 双搜键与 `[3] 设置` 页（`config.toml` 持久化）
- [ ] 实机运行 `/tmp/lento` 验收高清封面、分页加载、鼠标操作与设置页手感

## Step 2.5：核心体验打磨（已完成开发，待实机确认后提交）
- [x] 秒开启动优化：在 `credentials.json` 缓存 `username`，先秒开 TUI 再于后台异步拉起 `go-librespot`
- [x] 修复列表视口 `scrollTop` 状态管理，向上翻页不再粘底
- [x] 实现页面浏览历史栈（`Esc` / `Backspace` 返回上一页并恢复位置）
- [x] 取消鼠标捕获、精简底栏按钮、清洗主页描述中的 HTML `<a>` 标签
- [x] 设置页增加“退出登录 / 切换账号”功能
- [x] 实机运行 `/tmp/lento` 验证秒开速度、向上翻页、返回栈与切账号流程

## Step 3：功能与视觉进阶（已完成）
- [x] 重构主页为“左侧分组清单 + 右侧高清大图预览”工作台（`home_view.go`，彻底消除多图网格拥挤与闪烁）
- [x] 新增 `e/E` 跳转艺人详情页（多艺人自动弹出选择框）及 `A` 一键进入专辑页
- [x] 新增独立全屏沉浸歌词界面（`L` / `3` 键进出，艺人图/封面高斯模糊背景 + 1:1 锐利大字 + `j/k` 选句 `Enter` 跳转 + 非 Kitty 回退）
- [x] 接入 Linux MPRIS2 D-Bus 系统级媒体显示与双向控制（`internal/mpris`）
- [x] 播控全异步化、按需加载与跨页 Kitty 图层清理、修复歌单时长 `00:00` 与跨版本红心识别
- [ ] 补齐 `README.md`、`DEVELOPMENT.md` 与桌面 `.desktop` + `assets/lento.svg` 安装配置
