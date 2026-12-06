package i18n

import (
	"embed"
	"encoding/json"
	"os"
	"strings"
)

//go:embed locales/*.json
var localeFS embed.FS

// Messages 定义全局界面与提示文案的强类型集合。
// 新增翻译字段时需同步补充 locales/en.json 与 locales/zh-CN.json。
type Messages struct {
	NavHome           string `json:"nav_home"`
	NavQueue          string `json:"nav_queue"`
	SearchPlaceholder string `json:"search_placeholder"`
	LibraryTitle      string `json:"library_title"`
	FilterAll         string `json:"filter_all"`
	FilterPlaylist    string `json:"filter_playlist"`
	FilterAlbum       string `json:"filter_album"`
	FilterArtist      string `json:"filter_artist"`
	LikedSongs        string `json:"liked_songs"`
	NowPlaying        string `json:"now_playing"`
	EmptyPlaying      string `json:"empty_playing"`
	TracksCount       string `json:"tracks_count"`
	ColIndex          string `json:"col_index"`
	ColTitle          string `json:"col_title"`
	ColArtist         string `json:"col_artist"`
	ColAlbum          string `json:"col_album"`
	ColDuration       string `json:"col_duration"`
	HomeQuick         string `json:"home_quick"`
	HomeMadeForYou    string `json:"home_made_for_you"`
	HomeRecent        string `json:"home_recent"`
	HintBar           string `json:"hint_bar"`
	Loading           string `json:"loading"`
	SearchEmpty       string `json:"search_empty"`
	QueueEmpty        string `json:"queue_empty"`
}

// Load 根据配置语言（auto/zh-CN/en）加载内嵌翻译包。
// 始终先加载英文作为兜底默认值，再叠加目标语言 JSON，确保字段永不为空。
func Load(lang string) (Messages, string) {
	var msg Messages
	if raw, err := localeFS.ReadFile("locales/en.json"); err == nil {
		_ = json.Unmarshal(raw, &msg)
	}

	resolved := resolveLanguage(lang)
	if resolved == "zh-CN" {
		if raw, err := localeFS.ReadFile("locales/zh-CN.json"); err == nil {
			_ = json.Unmarshal(raw, &msg)
		}
	}
	return msg, resolved
}

func resolveLanguage(lang string) string {
	normalized := strings.ToLower(strings.TrimSpace(lang))
	if normalized == "zh" || normalized == "zh-cn" || normalized == "zh_cn" {
		return "zh-CN"
	}
	if normalized == "en" || strings.HasPrefix(normalized, "en-") || strings.HasPrefix(normalized, "en_") {
		return "en"
	}

	// auto 模式依次检查 LC_ALL 与 LANG 环境变量。
	for _, key := range []string{"LC_ALL", "LANG"} {
		val := strings.ToLower(os.Getenv(key))
		if strings.HasPrefix(val, "zh") {
			return "zh-CN"
		}
		if val != "" {
			break
		}
	}
	return "en"
}
