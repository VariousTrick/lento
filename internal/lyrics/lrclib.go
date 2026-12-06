package lyrics

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"time"
)

// FetchLRCLIB 当 Spotify 原生 color-lyrics 无歌词时，从开放歌词库 LRCLIB 获取同步歌词作为兜底。
func FetchLRCLIB(ctx context.Context, trackName, artistName, albumName string, durationMs int64) ([]Line, bool, error) {
	if trackName == "" || artistName == "" {
		return nil, false, nil
	}

	q := url.Values{}
	q.Set("track_name", trackName)
	q.Set("artist_name", artistName)
	if albumName != "" {
		q.Set("album_name", albumName)
	}
	if durationMs > 0 {
		q.Set("duration", fmt.Sprintf("%d", durationMs/1000))
	}

	endpoint := "https://lrclib.net/api/get?" + q.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, false, err
	}
	req.Header.Set("User-Agent", "lento/1.0 (terminal-spotify-player)")

	client := &http.Client{Timeout: 8 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return nil, false, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, false, nil
	}

	var data struct {
		SyncedLyrics string `json:"syncedLyrics"`
		PlainLyrics  string `json:"plainLyrics"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&data); err != nil {
		return nil, false, err
	}

	if data.SyncedLyrics != "" {
		lines := ParseLRC(data.SyncedLyrics)
		if len(lines) > 0 {
			return lines, true, nil
		}
	}
	return nil, false, nil
}
