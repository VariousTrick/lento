package spotify

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
	"time"
)

var htmlTagPattern = regexp.MustCompile(`<[^>]+>`)

func stripHTMLTags(s string) string {
	cleaned := htmlTagPattern.ReplaceAllString(s, "")
	return strings.TrimSpace(cleaned)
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
		limit = 20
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
							Data json.RawMessage `json:"data"`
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
		if t, ok := normalizeTrack(entry.Item.Data, ""); ok {
			tracks = append(tracks, t)
		}
	}
	return tracks, nil
}

// GetLibraryItems 拉取左栏音乐库条目（支持 Playlists / Albums）。
func (c *Client) GetLibraryItems(ctx context.Context, filter string, limit int) ([]LibraryItem, error) {
	if limit <= 0 {
		limit = 50
	}
	vars := map[string]any{
		"filters":                    []string{filter},
		"order":                      nil,
		"textFilter":                 "",
		"features":                   []string{},
		"limit":                      limit,
		"offset":                     0,
		"flatten":                    true,
		"expandedFolders":            []string{},
		"folderUri":                  nil,
		"includeFoldersWhenFlattening": true,
	}
	raw, err := c.queryPathfinder(ctx, "libraryV3", vars)
	if err != nil {
		return nil, err
	}

	var resp struct {
		Data struct {
			Me struct {
				LibraryV3 struct {
					Items []struct {
						Item struct {
							Data struct {
								TypeName string `json:"__typename"`
								URI      string `json:"uri"`
								Name     string `json:"name"`
								Profile  struct {
									Name string `json:"name"`
								} `json:"profile"`
								OwnerV2 struct {
									Data struct {
										Name string `json:"name"`
									} `json:"data"`
								} `json:"ownerV2"`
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
				} `json:"libraryV3"`
			} `json:"me"`
		} `json:"data"`
	}
	if err := json.Unmarshal(raw, &resp); err != nil {
		return nil, err
	}

	rows := resp.Data.Me.LibraryV3.Items
	out := make([]LibraryItem, 0, len(rows))
	for _, row := range rows {
		d := row.Item.Data
		switch d.TypeName {
		case "Playlist":
			if strings.HasPrefix(d.URI, "spotify:playlist:") {
				out = append(out, LibraryItem{
					URI:      d.URI,
					ID:       strings.TrimPrefix(d.URI, "spotify:playlist:"),
					Kind:     KindPlaylist,
					Name:     d.Name,
					Subtitle: d.OwnerV2.Data.Name,
				})
			}
		case "Album":
			if strings.HasPrefix(d.URI, "spotify:album:") {
				sub := ""
				if len(d.Artists.Items) > 0 {
					sub = d.Artists.Items[0].Profile.Name
				}
				out = append(out, LibraryItem{
					URI:      d.URI,
					ID:       strings.TrimPrefix(d.URI, "spotify:album:"),
					Kind:     KindAlbum,
					Name:     d.Name,
					Subtitle: sub,
				})
			}
		case "Artist":
			if strings.HasPrefix(d.URI, "spotify:artist:") {
				name := d.Profile.Name
				if name == "" {
					name = d.Name
				}
				out = append(out, LibraryItem{
					URI:  d.URI,
					ID:   strings.TrimPrefix(d.URI, "spotify:artist:"),
					Kind: KindArtist,
					Name: name,
				})
			}
		}
	}
	return out, nil
}

// GetLikedTracks 拉取“已点赞的歌曲”列表。
func (c *Client) GetLikedTracks(ctx context.Context, offset, limit int) ([]Track, int, error) {
	if limit <= 0 {
		limit = 50
	}
	vars := map[string]any{
		"offset": offset,
		"limit":  limit,
	}
	raw, err := c.queryPathfinder(ctx, "fetchLibraryTracks", vars)
	if err != nil {
		return nil, 0, err
	}

	var resp struct {
		Data struct {
			Me struct {
				Library struct {
					Tracks struct {
						TotalCount int `json:"totalCount"`
						Items      []struct {
							Track struct {
								URI  string          `json:"_uri"`
								Data json.RawMessage `json:"data"`
							} `json:"track"`
						} `json:"items"`
					} `json:"tracks"`
				} `json:"library"`
			} `json:"me"`
		} `json:"data"`
	}
	if err := json.Unmarshal(raw, &resp); err != nil {
		return nil, 0, err
	}

	t := resp.Data.Me.Library.Tracks
	tracks := make([]Track, 0, len(t.Items))
	for _, row := range t.Items {
		if tr, ok := normalizeTrack(row.Track.Data, row.Track.URI); ok {
			tracks = append(tracks, tr)
		}
	}
	return tracks, t.TotalCount, nil
}

// GetPlaylistTracks 拉取歌单曲目（自动过滤播客等非音乐行）。
func (c *Client) GetPlaylistTracks(ctx context.Context, playlistURI string, offset, limit int) ([]Track, int, error) {
	if limit <= 0 {
		limit = 50
	}
	vars := map[string]any{
		"uri":                       playlistURI,
		"offset":                    offset,
		"limit":                     limit,
		"enableWatchFeedEntrypoint": false,
	}
	raw, err := c.queryPathfinder(ctx, "fetchPlaylist", vars)
	if err != nil {
		return nil, 0, err
	}

	var resp struct {
		Data struct {
			PlaylistV2 struct {
				Content struct {
					TotalCount int `json:"totalCount"`
					Items      []struct {
						ItemV2 struct {
							Data json.RawMessage `json:"data"`
						} `json:"itemV2"`
					} `json:"items"`
				} `json:"content"`
			} `json:"playlistV2"`
		} `json:"data"`
	}
	if err := json.Unmarshal(raw, &resp); err != nil {
		return nil, 0, err
	}

	content := resp.Data.PlaylistV2.Content
	tracks := make([]Track, 0, len(content.Items))
	for _, row := range content.Items {
		if tr, ok := normalizeTrack(row.ItemV2.Data, ""); ok {
			tracks = append(tracks, tr)
		}
	}
	return tracks, content.TotalCount, nil
}

// GetTrack 通过 pathfinder getTrack 获取单曲的本地化详情（受 Accept-Language 控制）。
func (c *Client) GetTrack(ctx context.Context, trackURI string) (Track, error) {
	if !strings.HasPrefix(trackURI, "spotify:track:") {
		return Track{}, fmt.Errorf("无效曲目 URI: %s", trackURI)
	}
	raw, err := c.queryPathfinder(ctx, "getTrack", map[string]any{
		"uri": trackURI,
	})
	if err != nil {
		return Track{}, err
	}

	var resp struct {
		Data struct {
			TrackUnion struct {
				URI      string `json:"uri"`
				Name     string `json:"name"`
				Duration struct {
					TotalMilliseconds int64 `json:"totalMilliseconds"`
				} `json:"duration"`
				AlbumOfTrack struct {
					URI      string `json:"uri"`
					Name     string `json:"name"`
					CoverArt struct {
						Sources []rawImage `json:"sources"`
					} `json:"coverArt"`
				} `json:"albumOfTrack"`
				FirstArtist struct {
					Items []struct {
						URI     string `json:"uri"`
						Profile struct {
							Name string `json:"name"`
						} `json:"profile"`
					} `json:"items"`
				} `json:"firstArtist"`
				OtherArtists struct {
					Items []struct {
						URI     string `json:"uri"`
						Profile struct {
							Name string `json:"name"`
						} `json:"profile"`
					} `json:"items"`
				} `json:"otherArtists"`
			} `json:"trackUnion"`
		} `json:"data"`
	}
	if err := json.Unmarshal(raw, &resp); err != nil {
		return Track{}, err
	}

	t := resp.Data.TrackUnion
	if t.Name == "" {
		return Track{}, fmt.Errorf("未返回曲目信息")
	}

	var artists []string
	var artistRefs []ArtistRef
	artistURI := ""
	appendArtist := func(uri, name string) {
		if name != "" {
			artists = append(artists, name)
		}
		if strings.HasPrefix(uri, "spotify:artist:") {
			if artistURI == "" {
				artistURI = uri
			}
			if name != "" {
				artistRefs = append(artistRefs, ArtistRef{URI: uri, Name: name})
			}
		}
	}
	for _, a := range t.FirstArtist.Items {
		appendArtist(a.URI, a.Profile.Name)
	}
	for _, a := range t.OtherArtists.Items {
		appendArtist(a.URI, a.Profile.Name)
	}

	uri := t.URI
	if uri == "" {
		uri = trackURI
	}
	return Track{
		URI:        uri,
		ID:         strings.TrimPrefix(uri, "spotify:track:"),
		Name:       t.Name,
		Artist:     strings.Join(artists, ", "),
		ArtistURI:  artistURI,
		Artists:    artistRefs,
		Album:      t.AlbumOfTrack.Name,
		AlbumURI:   t.AlbumOfTrack.URI,
		CoverURL:   pickBestImage(t.AlbumOfTrack.CoverArt.Sources),
		DurationMs: t.Duration.TotalMilliseconds,
	}, nil
}

// GetAlbumTracks 拉取专辑曲目列表（用于专辑卡片与左栏专辑点开）。
func (c *Client) GetAlbumTracks(ctx context.Context, albumURI string, offset, limit int) ([]Track, int, error) {
	if limit <= 0 || limit > 100 {
		limit = 50
	}
	vars := map[string]any{
		"uri":    albumURI,
		"locale": "",
		"offset": offset,
		"limit":  limit,
	}
	raw, err := c.queryPathfinder(ctx, "getAlbum", vars)
	if err != nil {
		return nil, 0, err
	}

	var resp struct {
		Data struct {
			AlbumUnion struct {
				Name     string `json:"name"`
				CoverArt struct {
					Sources []rawImage `json:"sources"`
				} `json:"coverArt"`
				TracksV2 struct {
					TotalCount int `json:"totalCount"`
					Items      []struct {
						Track json.RawMessage `json:"track"`
					} `json:"items"`
				} `json:"tracksV2"`
			} `json:"albumUnion"`
		} `json:"data"`
	}
	if err := json.Unmarshal(raw, &resp); err != nil {
		return nil, 0, err
	}

	alb := resp.Data.AlbumUnion
	cover := pickBestImage(alb.CoverArt.Sources)
	tracks := make([]Track, 0, len(alb.TracksV2.Items))
	for _, row := range alb.TracksV2.Items {
		tr, ok := normalizeTrack(row.Track, "")
		if !ok {
			continue
		}
		if tr.Album == "" {
			tr.Album = alb.Name
		}
		if tr.CoverURL == "" {
			tr.CoverURL = cover
		}
		tracks = append(tracks, tr)
	}
	return tracks, alb.TracksV2.TotalCount, nil
}

// GetArtistDetail 拉取艺人热门曲目与专辑作品。
func (c *Client) GetArtistDetail(ctx context.Context, artistURI string) (*ArtistDetail, error) {
	if !strings.HasPrefix(artistURI, "spotify:artist:") {
		return nil, fmt.Errorf("无效的艺人 URI: %s", artistURI)
	}
	raw, err := c.queryPathfinder(ctx, "queryArtistOverview", map[string]any{
		"uri":          artistURI,
		"locale":       "",
		"preReleaseV2": false,
	})
	if err != nil {
		return nil, err
	}

	var resp struct {
		Data struct {
			ArtistUnion struct {
				URI     string `json:"uri"`
				Profile struct {
					Name string `json:"name"`
				} `json:"profile"`
				Visuals struct {
					HeaderImage struct {
						Sources []rawImage `json:"sources"`
					} `json:"headerImage"`
					AvatarImage struct {
						Sources []rawImage `json:"sources"`
					} `json:"avatarImage"`
				} `json:"visuals"`
				Discography struct {
					TopTracks struct {
						Items []struct {
							Track json.RawMessage `json:"track"`
						} `json:"items"`
					} `json:"topTracks"`
					Albums struct {
						Items []struct {
							Releases struct {
								Items []struct {
									URI  string `json:"uri"`
									Name string `json:"name"`
									Date struct {
										Year int `json:"year"`
									} `json:"date"`
								} `json:"items"`
							} `json:"releases"`
						} `json:"items"`
					} `json:"albums"`
					Singles struct {
						Items []struct {
							Releases struct {
								Items []struct {
									URI  string `json:"uri"`
									Name string `json:"name"`
									Date struct {
										Year int `json:"year"`
									} `json:"date"`
								} `json:"items"`
							} `json:"releases"`
						} `json:"items"`
					} `json:"singles"`
				} `json:"discography"`
			} `json:"artistUnion"`
		} `json:"data"`
	}
	if err := json.Unmarshal(raw, &resp); err != nil {
		return nil, err
	}

	au := resp.Data.ArtistUnion
	bgURL := pickBestImage(au.Visuals.HeaderImage.Sources)
	if bgURL == "" {
		bgURL = pickBestImage(au.Visuals.AvatarImage.Sources)
	}
	detail := &ArtistDetail{
		URI:           artistURI,
		Name:          au.Profile.Name,
		BackgroundURL: bgURL,
	}
	for _, row := range au.Discography.TopTracks.Items {
		if tr, ok := normalizeTrack(row.Track, ""); ok {
			detail.TopTracks = append(detail.TopTracks, tr)
		}
	}
	appendReleases := func(items []struct {
		Releases struct {
			Items []struct {
				URI  string `json:"uri"`
				Name string `json:"name"`
				Date struct {
					Year int `json:"year"`
				} `json:"date"`
			} `json:"items"`
		} `json:"releases"`
	}) {
		for _, item := range items {
			for _, rel := range item.Releases.Items {
				if !strings.HasPrefix(rel.URI, "spotify:album:") {
					continue
				}
				sub := detail.Name
				if rel.Date.Year > 0 {
					sub = fmt.Sprintf("%d", rel.Date.Year)
				}
				detail.Albums = append(detail.Albums, LibraryItem{
					URI:      rel.URI,
					ID:       strings.TrimPrefix(rel.URI, "spotify:album:"),
					Kind:     KindAlbum,
					Name:     rel.Name,
					Subtitle: sub,
				})
			}
		}
	}
	appendReleases(au.Discography.Albums.Items)
	appendReleases(au.Discography.Singles.Items)
	return detail, nil
}

// GetHomeSections 拉取主页个性化推荐栏目，并过滤播客与有声书卡片。
func (c *Client) GetHomeSections(ctx context.Context) ([]HomeSection, error) {
	vars := map[string]any{
		"timeZone": time.Now().Location().String(),
		"sp_t":     "",
	}
	raw, err := c.queryPathfinder(ctx, "home", vars)
	if err != nil {
		return nil, err
	}

	var resp struct {
		Data struct {
			Home struct {
				SectionContainer struct {
					Sections struct {
						Items []struct {
							URI  string `json:"uri"`
							Data struct {
								Title struct {
									TransformedLabel string `json:"transformedLabel"`
								} `json:"title"`
							} `json:"data"`
							SectionItems struct {
								Items []struct {
									Content struct {
										Data struct {
											TypeName    string `json:"__typename"`
											URI         string `json:"uri"`
											Name        string `json:"name"`
											Description string `json:"description"`
											Images      struct {
												Items []struct {
													Sources []rawImage `json:"sources"`
												} `json:"items"`
											} `json:"images"`
											CoverArt struct {
												Sources []rawImage `json:"sources"`
											} `json:"coverArt"`
											Profile struct {
												Name string `json:"name"`
											} `json:"profile"`
											Visuals struct {
												AvatarImage struct {
													Sources []rawImage `json:"sources"`
												} `json:"avatarImage"`
											} `json:"visuals"`
											OwnerV2 struct {
												Data struct {
													Name string `json:"name"`
												} `json:"data"`
											} `json:"ownerV2"`
											Artists struct {
												Items []struct {
													Profile struct {
														Name string `json:"name"`
													} `json:"profile"`
												} `json:"items"`
											} `json:"artists"`
										} `json:"data"`
									} `json:"content"`
								} `json:"items"`
							} `json:"sectionItems"`
						} `json:"items"`
					} `json:"sections"`
				} `json:"sectionContainer"`
			} `json:"home"`
		} `json:"data"`
	}
	if err := json.Unmarshal(raw, &resp); err != nil {
		return nil, err
	}

	rawSections := resp.Data.Home.SectionContainer.Sections.Items
	sections := make([]HomeSection, 0, len(rawSections))
	for _, sec := range rawSections {
		cards := make([]HomeCard, 0, len(sec.SectionItems.Items))
		for _, item := range sec.SectionItems.Items {
			d := item.Content.Data
			switch d.TypeName {
			case "Playlist":
				if !strings.HasPrefix(d.URI, "spotify:playlist:") {
					continue
				}
				sub := stripHTMLTags(d.Description)
				// 无描述时仅显示非 Spotify 官方的个人创建者名称，避免满屏重复 "Spotify"。
				if sub == "" && d.OwnerV2.Data.Name != "" && d.OwnerV2.Data.Name != "Spotify" {
					sub = d.OwnerV2.Data.Name
				}
				coverURL := ""
				if len(d.Images.Items) > 0 {
					coverURL = pickBestImage(d.Images.Items[0].Sources)
				}
				cards = append(cards, HomeCard{
					URI:      d.URI,
					Kind:     KindPlaylist,
					Title:    d.Name,
					Subtitle: sub,
					CoverURL: coverURL,
				})
			case "Album":
				if !strings.HasPrefix(d.URI, "spotify:album:") {
					continue
				}
				sub := ""
				if len(d.Artists.Items) > 0 {
					sub = d.Artists.Items[0].Profile.Name
				}
				cards = append(cards, HomeCard{
					URI:      d.URI,
					Kind:     KindAlbum,
					Title:    d.Name,
					Subtitle: sub,
					CoverURL: pickBestImage(d.CoverArt.Sources),
				})
			case "Artist":
				if !strings.HasPrefix(d.URI, "spotify:artist:") {
					continue
				}
				name := d.Profile.Name
				if name == "" {
					name = d.Name
				}
				cards = append(cards, HomeCard{
					URI:      d.URI,
					Kind:     KindArtist,
					Title:    name,
					CoverURL: pickBestImage(d.Visuals.AvatarImage.Sources),
				})
			}
		}
		if len(cards) == 0 {
			continue
		}
		sections = append(sections, HomeSection{
			URI:   sec.URI,
			Title: sec.Data.Title.TransformedLabel,
			Cards: cards,
		})
	}
	return sections, nil
}
