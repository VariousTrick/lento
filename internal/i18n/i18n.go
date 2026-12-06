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
type Messages struct {
	NavHome           string `json:"nav_home"`
	NavQueue          string `json:"nav_queue"`
	NavSettings       string `json:"nav_settings"`
	NavLyrics         string `json:"nav_lyrics"`
	LyricsEmpty       string `json:"lyrics_empty"`
	LyricsLoading     string `json:"lyrics_loading"`
	ArtistTopTracks   string `json:"artist_top_tracks"`
	ArtistAlbums      string `json:"artist_albums"`
	SearchPlaceholder string `json:"search_placeholder"`
	FilterPlaceholder string `json:"filter_placeholder"`
	LibraryTitle      string `json:"library_title"`
	FilterAll         string `json:"filter_all"`
	FilterPlaylist    string `json:"filter_playlist"`
	FilterAlbum       string `json:"filter_album"`
	FilterArtist      string `json:"filter_artist"`
	LikedSongs        string `json:"liked_songs"`
	NowPlaying        string `json:"now_playing"`
	NextUp            string `json:"next_up"`
	EmptyPlaying      string `json:"empty_playing"`
	TracksCount       string `json:"tracks_count"`
	ColIndex          string `json:"col_index"`
	ColTitle          string `json:"col_title"`
	ColArtist         string `json:"col_artist"`
	ColAlbum          string `json:"col_album"`
	ColDuration       string `json:"col_duration"`
	Loading           string `json:"loading"`
	LoadingMore       string `json:"loading_more"`
	SearchEmpty       string `json:"search_empty"`
	QueueEmpty        string `json:"queue_empty"`
	SettingsTitle     string `json:"settings_title"`
	SettingsSaved     string `json:"settings_saved"`
	SettingLanguage   string `json:"setting_language"`
	SettingBitrate    string `json:"setting_bitrate"`
	SettingBackend    string `json:"setting_backend"`
	SettingCover      string `json:"setting_cover"`
	SettingShowLiked  string `json:"setting_show_liked"`
	SettingLyricsBg     string `json:"setting_lyrics_bg"`
	SettingLyricsBgBlur string `json:"setting_lyrics_bg_blur"`
	SettingLyricsPrev   string `json:"setting_lyrics_prev"`
	SettingLyricsNext  string `json:"setting_lyrics_next"`
	SettingAccount     string `json:"setting_account"`
	SettingLogoutAct  string `json:"setting_logout_action"`
	EngineStarting    string `json:"engine_starting"`
	ShuffleLabel      string `json:"shuffle_label"`
	RepeatLabel       string `json:"repeat_label"`
	StateOn           string `json:"state_on"`
	StateOff          string `json:"state_off"`
	RepeatAll         string `json:"repeat_all"`
	RepeatOne         string `json:"repeat_one"`
	LikedToast        string `json:"liked_toast"`
	UnlikedToast      string `json:"unliked_toast"`
	QueuedToast       string `json:"queued_toast"`
	HelpTitle          string   `json:"help_title"`
	HelpLines          []string `json:"help_lines"`
	ArtistPickerTitle  string   `json:"artist_picker_title"`
	HomePreviewHint    string   `json:"home_preview_hint"`
	TrackLikedOnToast  string   `json:"track_liked_on_toast"`
	TrackLikedOffToast string   `json:"track_liked_off_toast"`
	SettingKeys        string   `json:"setting_keys"`
	HintBar            string   `json:"hint_bar"`
}

// Load 根据配置语言（auto/zh-CN/en）加载内嵌翻译包。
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
