package ui

import (
	"fmt"
	"strconv"
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"lento/internal/i18n"
)

const settingsItemCount = 10

func (m *Model) cycleSetting(delta int) tea.Cmd {
	switch m.settingCursor {
	case 0:
		langs := []string{"auto", "zh-CN", "en"}
		m.cfg.Language = nextOption(langs, m.cfg.Language, delta)
		newMsg, _ := i18n.Load(m.cfg.Language)
		m.msg = newMsg
	case 1:
		rates := []int{96, 160, 320}
		idx := 0
		for i, r := range rates {
			if r == m.cfg.Bitrate {
				idx = i
				break
			}
		}
		idx = (idx + delta + len(rates)) % len(rates)
		m.cfg.Bitrate = rates[idx]
	case 2:
		backends := []string{"pulseaudio", "alsa"}
		m.cfg.AudioBackend = nextOption(backends, m.cfg.AudioBackend, delta)
	case 3:
		modes := []string{"auto", "kitty", "sixel", "halfblock"}
		m.cfg.CoverMode = nextOption(modes, m.cfg.CoverMode, delta)
		m.coverProto = resolveCoverProtocol(m.cfg.CoverMode)
		m.refreshCoverRender()
	case 4:
		m.cfg.ShowTrackLiked = !m.cfg.ShowTrackLiked
	case 5:
		bgs := []string{"artist", "cover", "off"}
		m.cfg.LyricsBg = nextOption(bgs, m.cfg.LyricsBg, delta)
	case 6:
		m.cfg.LyricsBgBlur = clamp(m.cfg.LyricsBgBlur+delta, 0, 10)
	case 7:
		m.cfg.LyricsPrevLines = clamp(m.cfg.LyricsPrevLines+delta, 0, 10)
	case 8:
		m.cfg.LyricsNextLines = clamp(m.cfg.LyricsNextLines+delta, 0, 10)
	case 9:
		// 退出登录：清除本地凭据并安全退出程序，下次启动重新授权或切换账号。
		if m.tokenMgr != nil {
			_ = m.tokenMgr.Logout()
		}
		if m.coverProto == ProtoKitty {
			clearKittyCover()
		}
		return tea.Quit
	}

	if err := m.cfg.Save(); err != nil {
		m.statusErr = err.Error()
		return nil
	}
	m.settingNotice = m.msg.SettingsSaved
	return nil
}

func nextOption(opts []string, current string, delta int) string {
	idx := 0
	for i, o := range opts {
		if o == current {
			idx = i
			break
		}
	}
	idx = (idx + delta + len(opts)) % len(opts)
	return opts[idx]
}

func (m Model) renderSettingsContent(innerW, innerH int) string {
	var lines []string
	lines = append(lines, m.styles.title.Render(truncateWidth(m.msg.SettingsTitle, innerW)))
	lines = append(lines, m.styles.muted.Render(strings.Repeat("─", innerW)))

	likedState := m.msg.StateOff
	if m.cfg.ShowTrackLiked {
		likedState = m.msg.StateOn
	}
	blurVal := fmt.Sprintf("%d / 10", m.cfg.LyricsBgBlur)
	if m.settingEditing && m.settingCursor == 6 {
		blurVal = m.settingInput + "_"
	}
	prevVal := fmt.Sprintf("%d", m.cfg.LyricsPrevLines)
	if m.settingEditing && m.settingCursor == 7 {
		prevVal = m.settingInput + "_"
	}
	nextVal := fmt.Sprintf("%d", m.cfg.LyricsNextLines)
	if m.settingEditing && m.settingCursor == 8 {
		nextVal = m.settingInput + "_"
	}

	rows := []struct {
		label string
		value string
	}{
		{m.msg.SettingLanguage, m.cfg.Language},
		{m.msg.SettingBitrate, fmt.Sprintf("%d kbps", m.cfg.Bitrate)},
		{m.msg.SettingBackend, m.cfg.AudioBackend},
		{m.msg.SettingCover, fmt.Sprintf("%s (%s)", m.cfg.CoverMode, m.coverProto)},
		{m.msg.SettingShowLiked, likedState},
		{m.msg.SettingLyricsBg, m.cfg.LyricsBg},
		{m.msg.SettingLyricsBgBlur, blurVal + "  (Enter/0-9)"},
		{m.msg.SettingLyricsPrev, prevVal + "  (Enter/0-9)"},
		{m.msg.SettingLyricsNext, nextVal + "  (Enter/0-9)"},
		{m.msg.SettingAccount, m.msg.SettingLogoutAct},
	}

	maxRows := maxInt(3, innerH-6)
	start := scrollOffset(m.settingCursor, maxRows, len(rows))
	end := minInt(len(rows), start+maxRows)
	for i := start; i < end; i++ {
		r := rows[i]
		text := padRight(r.label, 24) + "◀ " + padRight(r.value, 32) + " ▶"
		if i == 9 {
			text = padRight(r.label, 24) + r.value
		}
		if i == m.settingCursor && m.focus == focusMain {
			lines = append(lines, m.styles.selectedRow.Render(padRight(text, innerW)))
		} else {
			lines = append(lines, m.styles.subtitle.Render(truncateWidth(text, innerW)))
		}
	}

	if m.settingNotice != "" {
		lines = append(lines, "")
		lines = append(lines, m.styles.playingText.Render(truncateWidth(m.settingNotice, innerW)))
	}

	lines = append(lines, "")
	lines = append(lines, m.styles.title.Render(truncateWidth(m.msg.SettingKeys, innerW)))
	lines = append(lines, m.styles.muted.Render(fmt.Sprintf(
		"  Search: %s / /   PlayPause: Space   Next: %s   Prev: %s   Back: Esc   Quit: %s",
		m.cfg.Keys.Search, m.cfg.Keys.Next, m.cfg.Keys.Prev, m.cfg.Keys.Quit,
	)))
	return strings.Join(lines, "\n")
}

// handleSettingNumberKey 处理设置项中的行内数字输入（歌词上文/下文显示句数）。
func (m Model) handleSettingNumberKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	k := msg.String()
	switch k {
	case "esc":
		m.settingEditing = false
		m.settingInput = ""
		return m, nil
	case "backspace":
		if len(m.settingInput) > 0 {
			m.settingInput = m.settingInput[:len(m.settingInput)-1]
		}
		return m, nil
	case "enter":
		m.settingEditing = false
		if m.settingInput != "" {
			if n, err := strconv.Atoi(m.settingInput); err == nil {
				n = clamp(n, 0, 10)
				if m.settingCursor == 6 {
					m.cfg.LyricsBgBlur = n
				} else if m.settingCursor == 7 {
					m.cfg.LyricsPrevLines = n
				} else if m.settingCursor == 8 {
					m.cfg.LyricsNextLines = n
				}
				if err := m.cfg.Save(); err != nil {
					m.statusErr = err.Error()
				} else {
					m.settingNotice = m.msg.SettingsSaved
				}
			}
		}
		m.settingInput = ""
		return m, nil
	}
	if len(k) == 1 && k[0] >= '0' && k[0] <= '9' && len(m.settingInput) < 2 {
		m.settingInput += k
	}
	return m, nil
}
