package spotify

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
)

// CheckLiked 批量查询指定曲目 URI 列表是否已加入“已点赞的歌曲”（单次最多 50 条）。
func (c *Client) CheckLiked(ctx context.Context, uris []string) (map[string]bool, error) {
	result := make(map[string]bool, len(uris))
	if len(uris) == 0 {
		return result, nil
	}

	const batchSize = 50
	for start := 0; start < len(uris); start += batchSize {
		end := start + batchSize
		if end > len(uris) {
			end = len(uris)
		}
		batch := uris[start:end]
		raw, err := c.queryPathfinder(ctx, "areEntitiesInLibrary", map[string]any{
			"uris": batch,
		})
		if err != nil {
			return result, err
		}

		var resp struct {
			Data struct {
				Lookup []struct {
					Data struct {
						Saved bool `json:"saved"`
					} `json:"data"`
				} `json:"lookup"`
			} `json:"data"`
		}
		if err := json.Unmarshal(raw, &resp); err != nil {
			return result, err
		}
		if len(resp.Data.Lookup) != len(batch) {
			continue
		}
		for i, u := range batch {
			result[u] = resp.Data.Lookup[i].Data.Saved
		}
	}
	return result, nil
}

// SetLiked 点赞或取消点赞指定曲目。
func (c *Client) SetLiked(ctx context.Context, trackURI string, liked bool) error {
	if !strings.HasPrefix(trackURI, "spotify:track:") {
		return fmt.Errorf("无效的曲目 URI: %s", trackURI)
	}
	op := "addToLibrary"
	if !liked {
		op = "removeFromLibrary"
	}
	raw, err := c.queryPathfinder(ctx, op, map[string]any{
		"libraryItemUris": []string{trackURI},
	})
	if err != nil {
		return err
	}

	var resp struct {
		Errors []struct {
			Message string `json:"message"`
		} `json:"errors"`
	}
	if err := json.Unmarshal(raw, &resp); err == nil && len(resp.Errors) > 0 {
		return fmt.Errorf("Spotify 拒绝操作: %s", resp.Errors[0].Message)
	}
	return nil
}
