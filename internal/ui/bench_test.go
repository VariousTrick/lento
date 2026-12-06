package ui

import (
	"fmt"
	"testing"

	"lento/internal/config"
	"lento/internal/i18n"
	"lento/internal/spotify"
)

func BenchmarkRenderLyricsLinesRGBA(b *testing.B) {
	if getLyricsFont() == nil {
		b.Skip("未找到可用系统字体")
	}
	prev := []string{"記憶も雪のように溶けて"}
	cur := "分開之後另一年的春天"
	next := []string{"那些有你在身邊的影片", "永遠不會褪色"}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = renderLyricsLinesRGBA(prev, cur, next, 1200, 800)
	}
}

func BenchmarkFilteredTracks_5000(b *testing.B) {
	tracks := make([]spotify.Track, 5000)
	for i := range tracks {
		tracks[i] = spotify.Track{
			URI:    fmt.Sprintf("spotify:track:%d", i),
			Name:   fmt.Sprintf("Song Title Number %d", i),
			Artist: fmt.Sprintf("Artist %d", i%50),
			Album:  fmt.Sprintf("Album %d", i%100),
		}
	}
	tracks[4500].Name = "That Don't Impress Me Much"
	m := Model{
		tracks: tracks,
		focus:  focusMain,
	}
	m.filterInput.SetValue("that")
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = m.filteredTracks()
	}
}

func BenchmarkView_FullVsCachedTick(b *testing.B) {
	tracks := make([]spotify.Track, 60)
	for i := range tracks {
		tracks[i] = spotify.Track{
			URI:        fmt.Sprintf("spotify:track:%d", i),
			Name:       fmt.Sprintf("Song Title %d", i),
			Artist:     "Artist Name",
			Album:      "Album Name",
			DurationMs: 220000,
		}
	}
	msg, _ := i18n.Load("zh-CN")
	m := Model{
		cfg:         &config.Config{},
		msg:         msg,
		width:       160,
		height:      45,
		view:        viewPlaylist,
		focus:       focusMain,
		tracks:      tracks,
		uiVer:       1,
		renderCache: &uiRenderCache{},
		styles:      newThemeStyles(),
	}

	b.Run("ColdOrChanged", func(b *testing.B) {
		for i := 0; i < b.N; i++ {
			m.uiVer++
			_ = m.View()
		}
	})
	b.Run("CachedTick", func(b *testing.B) {
		m.uiVer++
		_ = m.View()
		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			_ = m.View()
		}
	})
}
