package lyrics

import (
	"fmt"
	"regexp"
	"sort"
	"strings"
)

// Line 表示单行带毫秒时间戳的歌词。
type Line struct {
	StartMs int64
	Words   string
}

var lrcLinePattern = regexp.MustCompile(`^\[(\d{1,2}):(\d{2})(?:\.(\d{1,3}))?\](.*)$`)

// ParseLRC 解析标准 LRC 文本为按时间升序排列的歌词行切片。
func ParseLRC(raw string) []Line {
	raw = strings.ReplaceAll(raw, "\r\n", "\n")
	parts := strings.Split(raw, "\n")
	lines := make([]Line, 0, len(parts))

	for _, p := range parts {
		m := lrcLinePattern.FindStringSubmatch(strings.TrimSpace(p))
		if len(m) != 5 {
			continue
		}
		var min, sec, frac int64
		_, _ = fmt.Sscan(m[1], &min)
		_, _ = fmt.Sscan(m[2], &sec)
		if m[3] != "" {
			_, _ = fmt.Sscan(m[3], &frac)
			if len(m[3]) == 1 {
				frac *= 100
			} else if len(m[3]) == 2 {
				frac *= 10
			}
		}
		words := strings.TrimSpace(m[4])
		lines = append(lines, Line{
			StartMs: min*60000 + sec*1000 + frac,
			Words:   words,
		})
	}

	sort.Slice(lines, func(i, j int) bool {
		return lines[i].StartMs < lines[j].StartMs
	})
	return lines
}

// ActiveIndex 使用二分查找返回当前毫秒进度对应的歌词行索引；未开始返回 -1。
func ActiveIndex(lines []Line, posMs int64) int {
	if len(lines) == 0 {
		return -1
	}
	idx := sort.Search(len(lines), func(i int) bool {
		return lines[i].StartMs > posMs
	})
	return idx - 1
}
