<p align="center">
  <img src="assets/lento.svg" width="96" alt="lento logo" />
</p>

<h1 align="center">lento</h1>

面向 Linux（Arch）终端的原生 Spotify TUI 播放器，基于 Go 与 Bubble Tea 构建，聚焦音乐曲库浏览、搜索、个人推荐、队列管理、专辑封面与同步歌词（不包含播客 Podcast 功能）。

---

## 一、 已验证的现实前提与边界（实事求是）

### 已实测验证（Step 0 & Step 1）
1. **统一官方 PKCE 登录可行**：使用官方桌面/开源客户端共用 `client_id`（`65b708073fc0480ea92a077233ca87bd`）与本地回调 `http://127.0.0.1:5588/login`，无需用户手动注册 Spotify Developer App，也无需面对个人 `Development mode` 应用的接口阉割。
2. **内部查询与原生歌词链路畅通**：携带标准浏览器 `User-Agent` 后，**无需额外请求 `client-token`**，直接凭 PKCE `access_token` 即可打通：
   - `https://api-partner.spotify.com/pathfinder/v2/query`（账号信息、搜索、歌单、首页推荐与 Daily Mix）；
   - `https://spclient.wg.spotify.com/color-lyrics/v2/track/<id>`（需带 `app-platform: WebPlayer`，实测成功返回 `LINE_SYNCED` 逐行毫秒级同步歌词）。
3. **统一凭据出声验证通过**：实机运行验证 `go-librespot`（v0.10.7）受管子进程可直接复用同一份 PKCE `access_token` 与 `username`，在指定 `audio_backend: pulseaudio` 下成功连接 PipeWire/PulseAudio 并播放出声。

### 明确边界与取舍
- **依赖 Spotify Premium 账号**：音频流解密与 Spotify Connect 播放控制受限于官方订阅策略，仅支持 Premium 账号。
- **不接入播客（Podcast / Show / Episode）**：数据解析层直接过滤非 `spotify:track:` 条目，保持纯音乐体验与列表整洁。
- **内部 GraphQL 哈希维护风险**：`pathfinder` 依赖 `sha256Hash`（Persisted Query），Spotify 轮换哈希后需更新配置（通过外部 `hashes.json` 热覆盖解决，无需重新编译）。
- **TUI 布局与交互规范已拆分为独立文档**：详见 [UI.md](UI.md)（去除了播客、制作人、列表行内小图与重复迷你封面；右栏仅保留专辑封面与曲目核心信息，独立歌词界面后续单独设计）。

---

## 二、 核心架构与模块职责拆分

项目采用严格的单向依赖分层，**禁止跨层反向依赖或单文件杂糅多种关注点**：

```text
cmd/lento/main.go             # 程序入口：命令行参数、配置加载、信号与异常恢复
internal/
├── config/
│   ├── config.go             # 应用配置（~/.config/lento/config.toml）读写与默认值
│   └── hashes.go             # GraphQL 持久化查询哈希表（内置默认 + ~/.config/lento/hashes.json 覆盖）
├── auth/
│   ├── pkce.go               # OAuth 2.0 PKCE 本地 HTTP 回调登录与 Token 刷新
│   └── store.go              # Token 缓存持久化（~/.cache/lento/credentials.json，0600 权限）
├── spotify/                  # DataProvider 数据层（零第三方 Spotify SDK，纯 net/http）
│   ├── provider.go           # DataProvider 接口定义与统一请求客户端（UA / 语言 / 401 重试）
│   ├── pathfinder.go         # pathfinder/v2/query 封装（搜索、歌单、首页、Daily Mix、红心）
│   ├── spclient.go           # spclient 封装（color-lyrics 原生歌词、私人电台种子）
│   └── normalize.go          # 原始响应标准化为纯音乐模型，过滤播客与无效条目
├── lyrics/
│   ├── types.go              # 统一 LRC 时间轴行结构与二分查找当前高亮行
│   └── lrclib.go             # LRCLIB 第三方同步歌词兜底（Spotify 无自带歌词时启用）
├── player/                   # PlaybackBackend 播放引擎抽象层
│   ├── backend.go            # PlaybackBackend 接口（PlayContext / TogglePause / Seek / SetVolume / SubscribeEvents）
│   ├── golibrespot.go        # go-librespot 受管子进程（随机端口、Pdeathsig 防孤儿、WS/HTTP 控制）
│   └── soloist.go            # （预留可选）Spotify Soloist 本地 WebSocket 后端实现
├── i18n/                     # 多语言本地化层（//go:embed 内嵌，零外部依赖）
│   ├── i18n.go               # Messages 强类型结构体、自动回退英文与语言检测（auto/zh-CN/en）
│   └── locales/              # 独立翻译文件（en.json、zh-CN.json，便于后续扩展新语言）
└── app/                      # 核心状态协调层（连接 DataProvider、PlaybackBackend 与后续 TUI）
    ├── state.go              # 播放状态、本地 100ms 进度插值时钟与队列状态
    └── textwidth.go          # 基于显示列宽的中英文混排安全截断工具（替代切片截断）
```

### 关键架构决策说明

1. **`go-librespot` 必须作为“受管子进程”，严禁库级嵌入**
   - 主程序保持纯静态 Go 编译（`CGO_ENABLED=0`），不引入任何音频解码或 ALSA/PulseAudio/PipeWire C 库依赖，保证拷贝到其他同架构 Linux 机器即可直接运行。
   - Linux 下启动子进程必须设置 `SysProcAttr{Pdeathsig: syscall.SIGTERM}`，确保主程序异常退出或被强杀时子进程同步结束，不残留后台进程占用端口。
2. **`PlaybackBackend` 必须支持上下文连播**
   - 核心播放方法定为 `PlayContext(contextURI string, offsetTrackURI string)`，保证歌单连播、随机播放与电台续播由 Spotify Connect 状态机接管，不在 TUI 层维护易不同步的影子队列。
3. **统一凭据体系**
   - `auth` 模块通过官方桌面 `client_id` 获取的 OAuth 凭据，同时服务于 `spotify` 数据请求与 `go-librespot` 播放后端，避免用户经历两次浏览器授权。
4. **排版、键盘与多语言规范**
   - 中英文混排文本严禁使用 `s[:N]` 或按 `rune` 截断，统一通过 `textwidth.go`（`charmbracelet/x/ansi` / `go-runewidth`）按终端显示列宽截断。
   - 全局退出键固定为 `q`；专辑封面优先采用 24-bit TrueColor Unicode 半块字符（`▀`）渲染，避免与 Bubble Tea 差量文本刷新产生图形层闪烁冲突。
   - 界面文案统一通过 `internal/i18n` 读取（`locales/*.json` 配合 `//go:embed` 内嵌并自动回退英文），同时将当前语言同步至 Spotify 请求头 `Accept-Language`。
