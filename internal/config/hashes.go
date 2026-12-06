package config

import (
	"encoding/json"
	"os"
	"path/filepath"
)

// DefaultQueries 为内置的 Spotify pathfinder 持久化查询哈希表。
// 当 Spotify 服务端轮换某个查询的 sha256Hash 返回 PersistedQueryNotFound 时，
// 可在 ~/.config/lento/hashes.json 中覆盖对应键值，无需重新编译。
var DefaultQueries = map[string]string{
	"home":                        "3357ffed7961629ba92b4e0a41514e4d5004a14355c964c23ce442205c9e44a1",
	"homeSection":                 "d62af2714f2623c923cc9eeca4b9545b4363abaa9188a9e94e2b63b823419a2c",
	"browsePage":                  "f5c4e6d668f5716464a231c1cc8b22c1cbf6ad68b09929fd7de813a30581298b",
	"queryWhatsNewFeed":           "3b53dede3c6054e8b7c962dd280eb6761c5d1c82b06b039f4110d76a62b4966b",
	"profileAttributes":           "53bcb064f6cd18c23f752bc324a791194d20df612d8e1239c735144ab0399ced",
	"libraryV3":                   "390c78e5b951029bad359785e69b07b536a509c581cbcd0aded5e5067f187455",
	"fetchLibraryTracks":          "087278b20b743578a6262c2b0b4bcd20d879c503cc359a2285baf083ef944240",
	"fetchPlaylist":               "cd2275433b29f7316176e7b5b5e098ae7744724e1a52d63549c76636b3257749",
	"getAlbum":                    "b9bfabef66ed756e5e13f68a942deb60bd4125ec1f1be8cc42769dc0259b4b10",
	"queryArtistOverview":         "7f86ff63e38c24973a2842b672abe44c910c1973978dc8a4a0cb648edef34527",
	"queryArtistDiscographyAll":   "5e07d323febb57b4a56a42abbf781490e58764aa45feb6e3dc0591564fc56599",
	"searchTracks":                "bc1ca2fcd0ba1013a0fc88e6cc4f190af501851e3dafd3e1ef85840297694428",
	"getTrack":                    "612585ae06ba435ad26369870deaae23b5c8800a256cd8a57e08eddc25a37294",
	"areEntitiesInLibrary":        "134337999233cc6fdd6b1e6dbf94841409f04a946c5c7b744b09ba0dfe5a85ed",
	"addToLibrary":                "896ebcb47815681340860d121cb5d494e157e2a78d3950385cd54e0393c67148",
	"removeFromLibrary":           "896ebcb47815681340860d121cb5d494e157e2a78d3950385cd54e0393c67148",
	"addItemsToRootlist":          "bd9c5cae1ee80ebca05d7ed12fd394216f49a20ce72d9dc762868df0f14522ea",
	"removeItemsFromRootlist":     "3422f1866532820a1d8d0560f88542dbdbd35d0377ee5ecd49593590f5f1e86b",
	"addToPlaylist":               "47b2a1234b17748d332dd0431534f22450e9ecbb3d5ddcdacbd83368636a0990",
	"removeFromPlaylist":          "47b2a1234b17748d332dd0431534f22450e9ecbb3d5ddcdacbd83368636a0990",
}

// LoadQueries 返回合并了用户外部覆盖文件后的 GraphQL 查询哈希表。
// 若 hashes.json 不存在则静默回退默认值；若存在但格式非法则返回解析错误。
func LoadQueries(configDir string) (map[string]string, error) {
	merged := make(map[string]string, len(DefaultQueries))
	for k, v := range DefaultQueries {
		merged[k] = v
	}

	overridePath := filepath.Join(configDir, "hashes.json")
	raw, err := os.ReadFile(overridePath)
	if os.IsNotExist(err) {
		return merged, nil
	}
	if err != nil {
		return nil, err
	}

	var overrides map[string]string
	if err := json.Unmarshal(raw, &overrides); err != nil {
		return nil, err
	}
	for k, v := range overrides {
		if k != "" && v != "" {
			merged[k] = v
		}
	}
	return merged, nil
}
