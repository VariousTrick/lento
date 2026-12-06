package spotify

// ArtistRef 表示曲目关联的单个艺人引用（用于多艺人选择跳转）。
type ArtistRef struct {
	URI  string
	Name string
}

// Track 表示标准化后的纯音乐曲目模型（已过滤播客等非 track 条目）。
type Track struct {
	URI        string
	ID         string
	Name       string
	Artist     string
	ArtistURI  string
	Artists    []ArtistRef
	Album      string
	AlbumURI   string
	CoverURL   string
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

// LibraryKind 表示左栏音乐库条目类型。
type LibraryKind string

const (
	KindLiked    LibraryKind = "liked"
	KindPlaylist LibraryKind = "playlist"
	KindAlbum    LibraryKind = "album"
	KindArtist   LibraryKind = "artist"
)

// LibraryItem 表示左栏音乐库中的一个歌单、专辑或艺人条目。
type LibraryItem struct {
	URI      string
	ID       string
	Kind     LibraryKind
	Name     string
	Subtitle string
}

// HomeCard 表示主页推荐区域中的单个可点击卡片（歌单/专辑/艺人）。
type HomeCard struct {
	URI      string
	Kind     LibraryKind
	Title    string
	Subtitle string
	CoverURL string
}

// ArtistDetail 表示艺人详情页（热门歌曲与专辑作品）。
type ArtistDetail struct {
	URI           string
	Name          string
	BackgroundURL string
	TopTracks     []Track
	Albums        []LibraryItem
}

// HomeSection 表示主页中的一个推荐分组栏（例如每日推荐、热门合辑）。
type HomeSection struct {
	URI   string
	Title string
	Cards []HomeCard
}
