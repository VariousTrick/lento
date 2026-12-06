package ui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/x/ansi"
)

// truncateWidth 按终端实际显示列宽截断中英混排字符串，超出时末尾附加省略号。
// 严禁对含中文的多字节文本使用字节切片 s[:n] 或按 rune 长度截断。
func truncateWidth(s string, maxWidth int) string {
	if maxWidth <= 0 {
		return ""
	}
	if ansi.StringWidth(s) <= maxWidth {
		return s
	}
	return ansi.Truncate(s, maxWidth, "…")
}

// padRight 按终端实际显示列宽截断或右侧补空格至精确宽度。
func padRight(s string, width int) string {
	if width <= 0 {
		return ""
	}
	truncated := truncateWidth(s, width)
	w := ansi.StringWidth(truncated)
	if w >= width {
		return truncated
	}
	return truncated + strings.Repeat(" ", width-w)
}

// formatMs 将毫秒数格式化为 mm:ss。
func formatMs(ms int64) string {
	if ms < 0 {
		ms = 0
	}
	totalSec := ms / 1000
	return fmt.Sprintf("%02d:%02d", totalSec/60, totalSec%60)
}
