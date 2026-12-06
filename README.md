# lento

基于 Go 和 Bubble Tea 的 Linux 终端 Spotify 播放器，通过独立的 `go-librespot` 进程播放音乐。项目使用内置的公开 Spotify Client ID，不要求用户自行创建 Spotify Developer App。

---

## 核心特性

- **登录与播放**：使用 PKCE 完成 Spotify 授权并自动刷新令牌；默认请求 320 kbps 音频，可在设置中选择 96、160 或 320 kbps。实际可用音质取决于 Spotify 账号、服务端和网络条件。
- **主页与曲库**：浏览主页推荐、音乐库中的歌单和专辑、已点赞歌曲、队列，以及从曲目进入的艺人详情和专辑。支持 Spotify 全网搜索与列表本地过滤；过滤未加载完的长列表时会继续请求后续分页。
- **封面与终端显示**：封面支持 Kitty Graphics Protocol、Sixel 和 UTF-8 HalfBlock；终端面板使用透明背景。
- **全屏歌词（`L` / `3`）**：优先获取 Spotify 逐行同步歌词，未获取到时尝试 LRCLIB。Kitty 终端配合可用字体可显示物理像素歌词；其他环境使用字符排版降级显示。支持 `j/k` 选句并按 `Enter` 跳转。
- **Linux 桌面集成**：提供 MPRIS2 D-Bus 服务（`org.mpris.MediaPlayer2.lento`），可与 KDE、GNOME、Waybar 和 `playerctl` 等媒体控件交互。
- **播放状态与渲染**：保存随机、循环、音量等播放状态；暂停时停止进度定时刷新，普通页面的播放进度按秒刷新。

---

## 环境要求

- **操作系统**：Linux（PulseAudio / PipeWire-Pulse 或 ALSA 音频输出）
- **运行时依赖**：[`go-librespot`](https://github.com/devgianlu/go-librespot) 可执行文件，必须能从 `$PATH` 找到。
- **可选依赖**：
  - 支持 Kitty、Sixel 的终端可显示图形封面；不支持图形协议时使用 HalfBlock 字符封面。
  - Kitty 终端和可用的 CJK 字体（如 `noto-fonts-cjk`）用于高分辨率歌词文字；缺少字体或不使用 Kitty 时降级为字符排版。

---

## 构建与安装

### Arch Linux

[`lento-bin`](https://aur.archlinux.org/packages/lento-bin) 已发布到 AUR。使用 `paru` 或 `yay` 安装：

```bash
paru -S lento-bin
# 或
yay -S lento-bin
```

该二进制包面向 `x86_64`，并依赖 `go-librespot`。其他架构请从源码构建。

### 从源码构建

需要 Go 1.27.4 或更新版本：

```bash
git clone https://github.com/VariousTrick/lento.git
cd lento
CGO_ENABLED=0 go build -o lento ./cmd/lento
install -Dm755 lento ~/.local/bin/lento
```

也可以从 [GitHub Releases](https://github.com/VariousTrick/lento/releases) 下载预构建的 Linux `x86_64` 压缩包。

首次运行时需要通过浏览器完成 Spotify 授权。令牌默认保存在 `~/.cache/lento/credentials.json`，文件权限为 `0600`；后续启动会复用并按需刷新令牌。该路径遵循系统的 XDG 缓存目录设置。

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
- **按需性能剖析**：可通过 `LENTO_PPROF=127.0.0.1:6060 lento` 启动 pprof HTTP 服务，并用 `go tool pprof` 采集。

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

