package spotify

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

const (
	pathfinderURL = "https://api-partner.spotify.com/pathfinder/v2/query"
	spclientURL   = "https://spclient.wg.spotify.com"

	// 必须使用标准浏览器 User-Agent，否则 Spotify 网关会返回 403 Client/request not allowed。
	browserUserAgent = "Mozilla/5.0 (X11; Linux x86_64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36"
)

// Track 表示标准化后的纯音乐曲目模型（已过滤播客等非 track 条目）。
type Track struct {
	URI        string
	ID         string
	Name       string
	Artist     string
	Album      string
	DurationMs int64
}

// LyricLine 表示单行带毫秒时间戳的同步歌词。
type LyricLine struct {
	StartMs int64
	Words   string
}

// Profile 表示当前登录用户的核心档案信息。
type Profile struct {
	Username string
	Name     string
}

// Client 实现 DataProvider 的轻量 HTTP 客户端（不依赖第三方 Spotify SDK）。
type Client struct {
	httpClient *http.Client
	queries    map[string]string
	language   string
	getToken   func(ctx context.Context) (string, error)
}

// NewClient 创建 Spotify 数据客户端。
func NewClient(queries map[string]string, language string, getToken func(ctx context.Context) (string, error)) *Client {
	if language == "" {
		language = "zh-CN"
	}
	return &Client{
		httpClient: &http.Client{Timeout: 20 * time.Second},
		queries:    queries,
		language:   language,
		getToken:   getToken,
	}
}

// GetProfile 获取当前账号的 username 与显示名称。
func (c *Client) GetProfile(ctx context.Context) (*Profile, error) {
	raw, err := c.queryPathfinder(ctx, "profileAttributes", map[string]any{})
	if err != nil {
		return nil, err
	}

	var resp struct {
		Data struct {
			Me struct {
				Profile struct {
					Username string `json:"username"`
					Name     string `json:"name"`
				} `json:"profile"`
			} `json:"me"`
		} `json:"data"`
	}
	if err := json.Unmarshal(raw, &resp); err != nil {
		return nil, err
	}
	if resp.Data.Me.Profile.Username == "" {
		return nil, fmt.Errorf("未返回有效的 Spotify username")
	}
	return &Profile{
		Username: resp.Data.Me.Profile.Username,
		Name:     resp.Data.Me.Profile.Name,
	}, nil
}

// SearchTracks 搜索纯音乐曲目（自动过滤播客等非 track 结果）。
func (c *Client) SearchTracks(ctx context.Context, keyword string, limit int) ([]Track, error) {
	if limit <= 0 || limit > 30 {
		limit = 10
	}
	vars := map[string]any{
		"searchTerm":         keyword,
		"offset":             0,
		"limit":              limit,
		"numberOfTopResults": limit,
		"includeAudiobooks":  false,
		"includePreReleases": false,
	}
	raw, err := c.queryPathfinder(ctx, "searchTracks", vars)
	if err != nil {
		return nil, err
	}

	var resp struct {
		Data struct {
			SearchV2 struct {
				TracksV2 struct {
					Items []struct {
						Item struct {
							Data struct {
								URI      string `json:"uri"`
								Name     string `json:"name"`
								Duration struct {
									TotalMilliseconds int64 `json:"totalMilliseconds"`
								} `json:"duration"`
								AlbumOfTrack struct {
									Name string `json:"name"`
								} `json:"albumOfTrack"`
								Artists struct {
									Items []struct {
										Profile struct {
											Name string `json:"name"`
										} `json:"profile"`
									} `json:"items"`
								} `json:"artists"`
							} `json:"data"`
						} `json:"item"`
					} `json:"items"`
				} `json:"tracksV2"`
			} `json:"searchV2"`
		} `json:"data"`
	}
	if err := json.Unmarshal(raw, &resp); err != nil {
		return nil, err
	}

	items := resp.Data.SearchV2.TracksV2.Items
	tracks := make([]Track, 0, len(items))
	for _, entry := range items {
		d := entry.Item.Data
		// 仅保留 spotify:track: 开头的音乐曲目，过滤播客单集或无效条目。
		if !strings.HasPrefix(d.URI, "spotify:track:") {
			continue
		}
		artist := ""
		if len(d.Artists.Items) > 0 {
			artist = d.Artists.Items[0].Profile.Name
		}
		tracks = append(tracks, Track{
			URI:        d.URI,
			ID:         strings.TrimPrefix(d.URI, "spotify:track:"),
			Name:       d.Name,
			Artist:     artist,
			Album:      d.AlbumOfTrack.Name,
			DurationMs: d.Duration.TotalMilliseconds,
		})
	}
	return tracks, nil
}

// GetLyrics 从 spclient 拉取指定曲目的原生逐行同步歌词。
func (c *Client) GetLyrics(ctx context.Context, trackID string) ([]LyricLine, bool, error) {
	url := fmt.Sprintf("%s/color-lyrics/v2/track/%s?format=json&vocalRemoval=false&market=from_token", spclientURL, trackID)
	headers := map[string]string{
		// color-lyrics 必须携带 app-platform: WebPlayer，否则 Spotify 返回 HTTP 400。
		"app-platform": "WebPlayer",
	}
	raw, status, err := c.doJSON(ctx, http.MethodGet, url, nil, headers)
	if err != nil {
		return nil, false, err
	}
	if status == http.StatusNotFound {
		return nil, false, nil
	}
	if status != http.StatusOK {
		return nil, false, fmt.Errorf("color-lyrics 返回 HTTP %d: %s", status, string(raw))
	}

	var resp struct {
		Lyrics struct {
			SyncType string `json:"syncType"`
			Lines    []struct {
				StartTimeMs string `json:"startTimeMs"`
				Words       string `json:"words"`
			} `json:"lines"`
		} `json:"lyrics"`
	}
	if err := json.Unmarshal(raw, &resp); err != nil {
		return nil, false, err
	}

	lines := make([]LyricLine, 0, len(resp.Lyrics.Lines))
	for _, l := range resp.Lyrics.Lines {
		var ms int64
		_, _ = fmt.Sscan(l.StartTimeMs, &ms)
		lines = append(lines, LyricLine{
			StartMs: ms,
			Words:   l.Words,
		})
	}
	return lines, resp.Lyrics.SyncType == "LINE_SYNCED", nil
}

func (c *Client) queryPathfinder(ctx context.Context, name string, variables map[string]any) ([]byte, error) {
	hash, ok := c.queries[name]
	if !ok || hash == "" {
		return nil, fmt.Errorf("未配置 pathfinder 查询哈希: %s", name)
	}

	body := map[string]any{
		"variables":     variables,
		"operationName": name,
		"extensions": map[string]any{
			"persistedQuery": map[string]any{
				"version":    1,
				"sha256Hash": hash,
			},
		},
	}
	raw, status, err := c.doJSON(ctx, http.MethodPost, pathfinderURL, body, nil)
	if err != nil {
		return nil, err
	}
	if status != http.StatusOK {
		return nil, fmt.Errorf("pathfinder %s 返回 HTTP %d: %s", name, status, string(raw))
	}
	return raw, nil
}

func (c *Client) doJSON(ctx context.Context, method, url string, payload any, extraHeaders map[string]string) ([]byte, int, error) {
	token, err := c.getToken(ctx)
	if err != nil {
		return nil, 0, err
	}

	var bodyReader io.Reader
	if payload != nil {
		buf, err := json.Marshal(payload)
		if err != nil {
			return nil, 0, err
		}
		bodyReader = bytes.NewReader(buf)
	}

	req, err := http.NewRequestWithContext(ctx, method, url, bodyReader)
	if err != nil {
		return nil, 0, err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Accept-Language", c.language)
	req.Header.Set("User-Agent", browserUserAgent)
	if payload != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	for k, v := range extraHeaders {
		req.Header.Set(k, v)
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, 0, err
	}
	defer resp.Body.Close()

	raw, err := io.ReadAll(resp.Body)
	return raw, resp.StatusCode, err
}
