package spotify

import (
	"encoding/json"
	"strings"
)

type rawImage struct {
	URL   string `json:"url"`
	Width int    `json:"width"`
}

type rawTrackData struct {
	URI      string `json:"uri"`
	Name     string `json:"name"`
	Duration struct {
		TotalMilliseconds int64 `json:"totalMilliseconds"`
	} `json:"duration"`
	TrackDuration struct {
		TotalMilliseconds int64 `json:"totalMilliseconds"`
	} `json:"trackDuration"`
	AlbumOfTrack struct {
		URI      string `json:"uri"`
		Name     string `json:"name"`
		CoverArt struct {
			Sources []rawImage `json:"sources"`
		} `json:"coverArt"`
	} `json:"albumOfTrack"`
	Artists struct {
		Items []struct {
			URI     string `json:"uri"`
			Profile struct {
				Name string `json:"name"`
			} `json:"profile"`
		} `json:"items"`
	} `json:"artists"`
}

// normalizeTrack 将 Spotify 原始曲目 JSON 转为纯音乐 Track，非 track 类型返回 false。
func normalizeTrack(raw json.RawMessage, fallbackURI string) (Track, bool) {
	if len(raw) == 0 {
		return Track{}, false
	}
	var d rawTrackData
	if err := json.Unmarshal(raw, &d); err != nil {
		return Track{}, false
	}

	uri := d.URI
	if uri == "" {
		uri = fallbackURI
	}
	if !strings.HasPrefix(uri, "spotify:track:") {
		return Track{}, false
	}

	artists := make([]string, 0, len(d.Artists.Items))
	artistRefs := make([]ArtistRef, 0, len(d.Artists.Items))
	artistURI := ""
	for _, a := range d.Artists.Items {
		if a.Profile.Name != "" {
			artists = append(artists, a.Profile.Name)
		}
		if strings.HasPrefix(a.URI, "spotify:artist:") {
			if artistURI == "" {
				artistURI = a.URI
			}
			if a.Profile.Name != "" {
				artistRefs = append(artistRefs, ArtistRef{URI: a.URI, Name: a.Profile.Name})
			}
		}
	}

	durMs := d.Duration.TotalMilliseconds
	if durMs <= 0 {
		durMs = d.TrackDuration.TotalMilliseconds
	}

	return Track{
		URI:        uri,
		ID:         strings.TrimPrefix(uri, "spotify:track:"),
		Name:       d.Name,
		Artist:     strings.Join(artists, ", "),
		ArtistURI:  artistURI,
		Artists:    artistRefs,
		Album:      d.AlbumOfTrack.Name,
		AlbumURI:   d.AlbumOfTrack.URI,
		CoverURL:   pickBestImage(d.AlbumOfTrack.CoverArt.Sources),
		DurationMs: durMs,
	}, true
}

func pickBestImage(sources []rawImage) string {
	bestURL := ""
	bestWidth := -1
	for _, img := range sources {
		if img.URL != "" && img.Width > bestWidth {
			bestWidth = img.Width
			bestURL = img.URL
		}
	}
	return bestURL
}
