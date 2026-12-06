# lento

原生 Linux 终端 Spotify TUI 播放器，基于 Go + Bubble Tea 构建，后台托管 `go-librespot` 实现无广告、320kbps Ogg Vorbis 音频流播放，免除 Spotify Developer App 手动申请流程。

---

## 核心特性

- **开箱即用**：内置官方公开 Client ID + PKCE 授权与自动刷新，秒开主界面后异步拉起音频引擎。
- **多协议高清封面**：支持 Kitty Graphics Protocol、Sixel 与 UTF-8 HalfBlock 三种终端封面渲染，透明面板自动融入终端背景。
- **中文化元数据与全量浏览**：支持 `zh-CN` / `en` 界面切换与 Spotify 本地化曲目信息，覆盖主页分组清单预览、我的歌单、已点赞歌曲、关注艺人详情、专辑页、待播队列及全网/本地双模式搜索（长歌单按 `/` 自动按需补齐）。
- **独立全屏沉浸歌词（`L` / `3`）**：支持 Spotify 原生逐行同步歌词与 LRCLIB 兜底；在 Kitty 终端下支持艺人图/封面高斯模糊背景（可调模糊度 0–10）与 1:1 物理像素大字渲染，并支持 `j/k` 选句 `Enter` 跳转播放进度。
- **Linux 桌面集成**：内置纯 Go MPRIS2 D-Bus 服务（`org.mpris.MediaPlayer2.lento`），支持 KDE / GNOME / Waybar / `playerctl` 与键盘媒体键双向控制。
- **轻量低耗**：播放状态持久化（随机、循环、音量、界面偏好），待机停表零空转，支持 Header/Body 局部区块渲染缓存。

---

## 环境要求

- **操作系统**：Linux（PulseAudio / PipeWire-Pulse 或 ALSA 音频输出）
- **运行时依赖**：[`go-librespot`](https://github.com/devgianlu/go-librespot)（需位于 `$PATH` 或 `~/.local/bin/go-librespot`）
- **可选依赖**：
  - 支持 Kitty 或 Sixel 图形协议的终端（如 Kitty、WezTerm、Ghostty、foot）以获得高清封面与全屏模糊歌词背景；
  - 系统安装常见 CJK 字体（如 `noto-fonts-cjk`）用于全屏大字歌词渲染（无字体或非 Kitty 终端自动降级为大留白字符排版）。

---

## 构建与安装

需要 Go 1.24+ 工具链，纯 Go 零 CGO 编译：

```bash
git clone <your-repo-url> lento
cd lento
CGO_ENABLED=0 go build -o lento ./cmd/lento
install -Dm755 lento ~/.local/bin/lento
```

首次运行 `lento` 会自动打开浏览器完成一次 Spotify PKCE 授权，之后凭据保存在 `~/.cache/lento/credentials.json`（权限 `0600`），后续启动免登录直达。

---

## 常用快捷键

| 按键 | 作用 |
| :--- | :--- |
| `j` / `k`、`↑` / `↓` | 移动光标（歌词页可浏览歌词） |
| `PgUp` / `PgDn` | 整页翻页 |
| `h` / `l`、`←` / `→` | 主页按分组跳转 / 切换设置项 |
| `Tab` | 在左栏（音乐库）与主区之间切换焦点 |
| `Enter` | 打开歌单/卡片、起播曲目、或歌词页跳转该句时间 |
| `Esc` / `Backspace` | 返回上一页 / 清除当前本地过滤 |
| `Space` / `n` / `p` | 播放暂停 / 下一首 / 上一首 |
| `s` / `r` / `-` / `=` | 随机开关 / 循环切换 / 音量增减 |
| `f` / `t` / `a` | 点赞切换 / 开关列表收藏列 / 加入队列 |
| `e` / `E` / `A` | 进入选中或播放中歌曲的艺人页（多艺人可选）/ 专辑页 |
| `Ctrl+F` / `/` | 全网搜索 Spotify / 当前列表本地过滤 |
| `1` `2` `3` `4` / `L` | 切换主页、队列、歌词、设置 / 一键进出全屏歌词 |
| `?` / `q` | 打开快捷键帮助 / 退出 |

完整快捷键与配置说明见 [KEYBINDINGS.md](KEYBINDINGS.md)。

---

## 配置与调试

- **主配置文件**：`~/.config/lento/config.toml`（可在 `[4] 设置` 页可视化修改并自动保存）
- **GraphQL 哈希热修复**：若 Spotify 轮换某个接口哈希，可在 `~/.config/lento/hashes.json` 覆盖对应键值，无需重新编译。
- **按需性能剖析**：平时零开销；需要排查热点时可通过 `LENTO_PPROF=127.0.0.1:6060 lento` 启动并配合 `go tool pprof` 采集。

---

## 相关文档

- [更新日志 (CHANGELOG.md)](CHANGELOG.md)
- [架构设计 (DESIGN.md)](DESIGN.md)
- [界面规范 (UI.md)](UI.md)
- [快捷键手册 (KEYBINDINGS.md)](KEYBINDINGS.md)
- [实施路线图 (PLAN.md)](PLAN.md)

---

## 开源协议

本项目基于 [MIT License](LICENSE) 开源。

