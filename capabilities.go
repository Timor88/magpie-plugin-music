package main

import (
	"slices"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/guohuiyuan/go-music-api/service"
	"github.com/guohuiyuan/music-lib/model"
)

// Both clients use this ordered registry. "Supported" means an adapter is
// installed, not that every track is available with the current account.
type feature struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Group    string `json:"group"`
	supports func(string) bool
}

var features = []feature{
	{"search", "单曲搜索", "单曲", func(s string) bool { return service.GetSearchFunc(s) != nil }},
	{"download", "下载", "单曲", func(s string) bool { return service.GetDownloadFunc(s) != nil }},
	{"lyrics", "歌词", "单曲", func(s string) bool { return service.GetLyricFunc(s) != nil }},
	{"song_link", "歌曲解析", "单曲", func(s string) bool { return service.GetParseFunc(s) != nil }},
	{"playlist_search", "歌单搜索", "歌单", func(s string) bool { return service.GetPlaylistSearchFunc(s) != nil }},
	{"recommend", "歌单推荐", "歌单", func(s string) bool {
		return slices.Contains(service.GetRecommendSourceNames(), s) && service.GetRecommendFunc(s) != nil
	}},
	{"playlist", "歌单歌曲", "歌单", func(s string) bool { return service.GetPlaylistDetailFunc(s) != nil }},
	{"playlist_link", "歌单链接解析", "歌单", func(s string) bool { return service.GetParsePlaylistFunc(s) != nil }},
	{"album_search", "专辑搜索", "专辑", func(s string) bool { return service.GetAlbumSearchFunc(s) != nil }},
	{"album", "专辑歌曲", "专辑", func(s string) bool { return service.GetAlbumDetailFunc(s) != nil }},
	{"album_link", "专辑链接解析", "专辑", func(s string) bool { return service.GetParseAlbumFunc(s) != nil }},
	{"user_playlists", "个人歌单", "账号", func(s string) bool {
		return slices.Contains(service.GetUserPlaylistSourceNames(), s) && newPersonalProvider(s, "") != nil
	}},
	{"qr_login", "扫码登录", "账号", func(s string) bool { return slices.Contains(accountSources, s) }},
	{"playlist_categories", "歌单分类", "歌单", func(s string) bool {
		return slices.Contains(service.GetPlaylistCategorySourceNames(), s) && service.GetPlaylistCategoriesFunc(s) != nil && service.GetCategoryPlaylistsFunc(s) != nil
	}},
}

type platformInfo struct {
	ID           string            `json:"id"`
	Name         string            `json:"name"`
	Charts       bool              `json:"charts"`
	Albums       bool              `json:"albums"`
	Capabilities map[string]string `json:"capabilities"`
}

func platformCatalog() []platformInfo {
	var rows []platformInfo
	for _, s := range service.GetAllSourceNames() {
		caps := map[string]string{}
		for _, f := range features {
			status := "supported"
			switch {
			case !f.supports(s):
				status = "unsupported"
			case f.ID == "download" && (s == "apple" || s == "spotify"):
				status = "preview"
			case f.ID == "playlist_search" && (s == "qianqian" || s == "jamendo"):
				status = "unstable"
			}
			caps[f.ID] = status
		}
		rows = append(rows, platformInfo{s, service.GetSourceDescription(s), slices.Contains(service.GetTopListSourceNames(), s), caps["album"] != "unsupported", caps})
	}
	return rows
}

func listPlatforms(quality string, config *sourceConfig) gin.HandlerFunc {
	catalog := platformCatalog()
	return func(c *gin.Context) {
		filter, source := c.Query("feature"), c.Query("source")
		if filter != "" && !slices.ContainsFunc(features, func(f feature) bool { return f.ID == filter }) {
			fail(c, 400, "未知平台能力")
			return
		}
		rows := []platformInfo{}
		for _, p := range catalog {
			if (source == "" || source == p.ID) && p.Capabilities[filter] != "unsupported" {
				rows = append(rows, p)
			}
		}
		success(c, gin.H{"platforms": rows, "features": features, "quality": quality, "enabled_sources": config.list(), "default_sources": defaultSources})
	}
}

func recommendations(c *gin.Context) {
	sources := c.QueryArray("sources")
	for _, s := range sources {
		if !slices.Contains(service.GetRecommendSourceNames(), s) {
			fail(c, 400, service.GetSourceDescription(s)+" 不支持歌单推荐，请切换平台")
			return
		}
	}
	rows, failed := searchSources("", sources, func(s string) service.SearchPlaylistFunc {
		fn := service.GetRecommendFunc(s)
		if fn == nil {
			return nil
		}
		return func(string) ([]model.Playlist, error) { return fn() }
	}, func(p *model.Playlist, s string) { p.Source = s })
	if len(failed) == len(sources) {
		fail(c, 502, "歌单推荐暂时不可用，请稍后重试")
		return
	}
	// Keep the original REST array format. Include partial failures separately.
	if len(failed) > 0 {
		c.Header("X-Music-Failed-Sources", strings.Join(failed, ","))
	}
	success(c, rows)
}
