package main

import (
	"net/url"
	"regexp"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/guohuiyuan/go-music-api/service"
	"github.com/guohuiyuan/music-lib/model"
)

var spotifyURI = regexp.MustCompile("^spotify:(track|playlist|album):[A-Za-z0-9]{22}$")

// Match only the URL host, never text in the path, userinfo or query.
func shareSource(raw string) string {
	if spotifyURI.MatchString(raw) {
		return "spotify"
	}
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.User != nil || u.Host != u.Hostname() || strings.ContainsAny(raw, "\\\r\n\t") {
		return ""
	}
	host := strings.ToLower(u.Hostname())
	for _, p := range []struct{ domain, id string }{
		{"music.163.com", "netease"}, {"163cn.tv", "netease"}, {"y.qq.com", "qq"}, {"qqmusic.qq.com", "qq"},
		{"5sing.kugou.com", "fivesing"}, {"kugou.com", "kugou"}, {"kuwo.cn", "kuwo"}, {"migu.cn", "migu"},
		{"douyin.com", "soda"}, {"qishui.com", "soda"}, {"music.apple.com", "apple"}, {"itunes.apple.com", "apple"},
		{"open.spotify.com", "spotify"}, {"91q.com", "qianqian"}, {"joox.com", "joox"}, {"bilibili.com", "bilibili"},
		{"b23.tv", "bilibili"}, {"jamendo.com", "jamendo"},
	} {
		if host == p.domain || strings.HasSuffix(host, "."+p.domain) {
			return p.id
		}
	}
	return ""
}

func isLink(raw string) bool {
	lower := strings.ToLower(raw)
	return strings.HasPrefix(lower, "http://") || strings.HasPrefix(lower, "https://") || strings.HasPrefix(lower, "spotify:")
}

func linkTypes(raw, kind string) []string {
	if kind != "" && kind != "auto" {
		return []string{kind}
	}
	// Some song parsers also accept a bare number at the end of an album URL.
	u, _ := url.Parse(raw)
	if shareSource(raw) == "apple" && u.Query().Get("i") != "" {
		return []string{"song"}
	}
	path := strings.ToLower(u.Path + "/" + u.Fragment + "/" + u.Opaque)
	for _, part := range strings.FieldsFunc(path, func(r rune) bool { return r == '/' || r == ':' || r == '?' }) {
		switch part {
		case "playlist", "playlists", "playlistdetail", "songlist", "taoge", "dj":
			return []string{"playlist"}
		case "album", "albums", "albumdetail":
			return []string{"album"}
		case "song", "songs", "songdetail", "track":
			return []string{"song"}
		}
	}
	return []string{"song", "playlist", "album"}
}

func resolveLink(c *gin.Context, raw, kind string, legacy bool) {
	s := shareSource(raw)
	if s == "" {
		fail(c, 400, "请输入支持的音乐分享链接")
		return
	}
	for _, typ := range linkTypes(raw, kind) {
		if c.Request.Context().Err() != nil {
			return
		}
		if typ == "song" {
			fn := service.GetParseFunc(s)
			if fn == nil {
				continue
			}
			song, err := fn(raw)
			if err != nil || song == nil || song.ID == "" {
				continue
			}
			song.Source = s
			song.Extra = nil
			song.URL = ""
			success(c, gin.H{"type": "song", "resolved_type": typ, "source": s, "songs": []model.Song{*song}})
			return
		}
		fn := service.GetParsePlaylistFunc(s)
		// A shared link is public, never resolve it with a private account.
		if p := newPersonalProvider(s, ""); p != nil {
			fn = p.ParsePlaylist
		}
		if typ == "album" {
			fn = service.GetParseAlbumFunc(s)
		}
		if fn == nil {
			continue
		}
		collection, songs, err := fn(raw)
		if err != nil || collection == nil {
			continue
		}
		collection.Source = s
		collection.Extra = nil
		for i := range songs {
			songs[i].Source = s
			songs[i].Extra = nil
			songs[i].URL = ""
		}
		if legacy && c.Query("type") == typ {
			success(c, gin.H{"type": typ, typ + "s": []model.Playlist{*collection}})
			return
		}
		if songs == nil {
			songs = []model.Song{}
		}
		success(c, gin.H{"type": "song", "source": s, "resolved_type": typ, "collection": collection, "songs": songs})
		return
	}
	fail(c, 422, service.GetSourceDescription(s)+" 无法解析该链接，请核对类型或改用公开的完整链接")
}
