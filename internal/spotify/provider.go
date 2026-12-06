package spotify

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"
)

const (
	pathfinderURL = "https://api-partner.spotify.com/pathfinder/v2/query"
	spclientURL   = "https://spclient.wg.spotify.com"

	// 必须使用标准浏览器 User-Agent，否则 Spotify 网关会返回 403 Client/request not allowed。
	browserUserAgent = "Mozilla/5.0 (X11; Linux x86_64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36"
)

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
