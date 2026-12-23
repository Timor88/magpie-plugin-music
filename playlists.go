package main

import (
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/guohuiyuan/go-music-api/service"
	"github.com/guohuiyuan/music-lib/kugou"
	"github.com/guohuiyuan/music-lib/model"
	"github.com/guohuiyuan/music-lib/netease"
	"github.com/guohuiyuan/music-lib/qq"
	"github.com/guohuiyuan/music-lib/soda"
	"github.com/guohuiyuan/music-lib/spotify"
)

// Instantiate from one snapshot: a logout or account switch must never
// turn an in-flight request into a read of a different user's library.
type personalProvider interface {
	GetUserPlaylists(int, int) ([]model.Playlist, error)
	GetPlaylistSongs(string) ([]model.Song, error)
	ParsePlaylist(string) (*model.Playlist, []model.Song, error)
}

func newPersonalProvider(source, credential string) personalProvider {
	switch source {
	case "netease":
		return netease.New(credential)
	case "qq":
		return qq.New(credential)
	case "kugou":
		return kugou.New(credential)
	case "soda":
		return soda.New(credential)
	case "spotify":
		return spotify.New(credential)
	}
	return nil
}

func (a *accounts) credential(s string) string {
	if slices.Contains(manualSources, s) {
		return a.manual[s]
	}
	return service.CM.Get(s)
}
func (a *accounts) share(c *gin.Context) {
	s := c.Param("source")
	var input struct{ Enabled *bool }
	if !slices.Contains(service.GetUserPlaylistSourceNames(), s) || c.ShouldBindJSON(&input) != nil || input.Enabled == nil {
		fail(c, 400, "无效的个人歌单授权")
		return
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	info := a.info[s]
	if *input.Enabled && (a.credential(s) == "" || slices.Contains([]string{"expired", "denied", "unsaved"}, info.State)) {
		fail(c, 409, "请先连接有效账号")
		return
	}
	info.Shared = *input.Enabled
	a.info[s] = info
	a.version[s]++
	success(c, info)
}

func pageParams(c *gin.Context) (int, int, bool) {
	page, e := strconv.Atoi(c.DefaultQuery("page", "1"))
	limit, f := strconv.Atoi(c.DefaultQuery("limit", "20"))
	if e != nil || f != nil || page < 1 || page > 1000 || limit < 1 || limit > 50 {
		fail(c, 400, "页码范围 1–1000，每页 1–50 条")
		return 0, 0, false
	}
	return page, limit, true
}

func playlistCategories(c *gin.Context) {
	s := c.Query("source")
	fn := service.GetPlaylistCategoriesFunc(s)
	if !slices.Contains(service.GetPlaylistCategorySourceNames(), s) || fn == nil {
		fail(c, 400, "该平台不支持歌单分类")
		return
	}
	list, err := fn()
	if err != nil {
		fail(c, 502, "暂时无法读取歌单分类，请稍后重试")
		return
	}
	rows := []model.PlaylistCategory{}
	for _, v := range list {
		if v.ID == "" || v.Name == "" {
			continue
		}
		v.Source = s
		v.Extra = nil
		rows = append(rows, v)
	}
	success(c, gin.H{"source": s, "categories": rows})
}

// Netease reshuffles public categories on each request. Share a short
// snapshot across clients and back navigation, never across accounts.
type categoryKey struct {
	id          string
	page, limit int
}
type categorySnapshot struct {
	until time.Time
	rows  []model.Playlist
}
type publicPages struct {
	mu        sync.Mutex
	snapshots map[categoryKey]categorySnapshot
}

func (p *publicPages) snapshot(key categoryKey, fresh []model.Playlist) []model.Playlist {
	p.mu.Lock()
	defer p.mu.Unlock()
	now := time.Now()
	if cached, ok := p.snapshots[key]; ok && now.Before(cached.until) {
		return cached.rows
	}
	if len(fresh) == 0 {
		return nil
	}
	if len(p.snapshots) >= 32 {
		var oldest categoryKey
		var expiry time.Time
		for k, page := range p.snapshots {
			if expiry.IsZero() || page.until.Before(expiry) {
				oldest, expiry = k, page.until
			}
		}
		delete(p.snapshots, oldest)
	}
	if p.snapshots == nil {
		p.snapshots = make(map[categoryKey]categorySnapshot)
	}
	p.snapshots[key] = categorySnapshot{now.Add(time.Minute), fresh}
	return fresh
}

func (p *publicPages) categoryPlaylists(c *gin.Context) {
	s, id := c.Query("source"), strings.TrimSpace(c.Query("category"))
	fn := service.GetCategoryPlaylistsFunc(s)
	if !slices.Contains(service.GetPlaylistCategorySourceNames(), s) || fn == nil || id == "" || len(id) > 512 || strings.ContainsAny(id, "\\?#\r\n") || strings.Contains(id, "://") || strings.Contains(id, "..") {
		fail(c, 400, "请选择有效的平台和分类 ID")
		return
	}
	page, limit, ok := pageParams(c)
	if !ok {
		return
	}
	key := categoryKey{id, page, limit}
	if s == "netease" {
		if list := p.snapshot(key, nil); list != nil {
			sendPlaylists(c, s, list, page, limit, false)
			return
		}
		fn = netease.New("").GetCategoryPlaylists
	}
	list, err := fn(id, page, limit)
	if err != nil {
		fail(c, 502, "未能读取分类歌单，请尝试其他分类")
		return
	}
	if s == "netease" {
		list = p.snapshot(key, list)
	}
	sendPlaylists(c, s, list, page, limit, false)
}
func sendPlaylists(c *gin.Context, s string, list []model.Playlist, page, limit int, private bool) {
	rows := []model.Playlist{}
	for _, v := range list {
		if v.ID == "" {
			continue
		}
		v.Extra = nil
		v.Source = s
		if private {
			v.Link = ""
			v.Description = ""
			v.Creator = ""
			v.Cover = ""
		}
		rows = append(rows, v)
		if len(rows) == limit {
			break
		}
	}
	success(c, gin.H{"type": "playlist", "source": s, "playlists": rows, "page": page, "limit": limit, "has_more": len(rows) == limit && page < 1000})
}

func (a *accounts) personal(pageKey string, detail bool) gin.HandlerFunc {
	return func(c *gin.Context) {
		s, id := c.Query("source"), strings.TrimSpace(c.Query("id"))
		page, limit, ok := pageParams(c)
		if !ok {
			return
		}
		supported := slices.Contains(service.GetUserPlaylistSourceNames(), s)
		if !detail && !supported {
			fail(c, 400, "该平台不支持个人歌单")
			return
		}
		web := c.GetHeader("X-Music-Client") == pageKey
		var credential string
		var version uint64
		allowed := false
		if a != nil && supported {
			a.mu.Lock()
			allowed = web || a.mcpKey != "" && c.GetHeader("X-Music-Plugin") == a.mcpKey && a.info[s].Shared
			if allowed {
				credential = a.credential(s)
				version = a.version[s]
			}
			a.mu.Unlock()
		}
		if !detail || s == "qq" && strings.HasPrefix(id, "profile:") {
			if !allowed {
				fail(c, 403, "个人歌单未授权。请在本机 Music 的账号管理中允许该平台的 MCP 访问")
				return
			}
			if credential == "" {
				fail(c, 401, "请在账号管理中登录或连接该平台")
				return
			}
		}
		// Anonymous public details must not use the process-wide account cookie.
		var p personalProvider
		access := credential
		if supported {
			factory := newPersonalProvider
			if a != nil {
				factory = a.provider
			}
			if s == "spotify" && credential != "" {
				var state string
				access, state = a.spotifyAccess(c.Request.Context(), version, false)
				if access == "" {
					if state == "expired" || state == "denied" {
						a.blockSpotify(version, state)
						fail(c, 401, "Spotify 授权失效或权限不足，请更新凭据")
					} else if state == "unsaved" {
						a.blockSpotify(version, state)
						fail(c, 503, "Spotify 刷新结果未能保存，请检查钥匙串")
					} else {
						fail(c, 502, "暂时无法连接 Spotify，请稍后重试")
					}
					return
				}
			}
			p = factory(s, access)
		}
		var lists []model.Playlist
		var songs []model.Song
		var err error
		if detail {
			var fn func(string) ([]model.Song, error)
			if p != nil {
				fn = p.GetPlaylistSongs
			} else {
				fn = service.GetPlaylistDetailFunc(s)
			}
			if fn == nil {
				fail(c, 400, "不支持该平台的歌单")
				return
			}
			songs, err = fn(id)
		} else {
			lists, err = p.GetUserPlaylists(page, limit)
		}
		if err != nil && s == "spotify" && credential != "" {
			// A token can be revoked ahead of its advertised expiry. Check
			// once, and retry only if the token really changed.
			fresh, state := a.spotifyAccess(c.Request.Context(), version, true)
			if state == "expired" || state == "denied" {
				a.blockSpotify(version, state)
				fail(c, 401, "Spotify 授权失效或权限不足，请更新凭据")
				return
			}
			if state == "unsaved" {
				a.blockSpotify(version, state)
				fail(c, 503, "Spotify 刷新结果未能保存，请检查钥匙串")
				return
			}
			if fresh != "" && fresh != access {
				p = a.provider(s, fresh)
				if detail {
					songs, err = p.GetPlaylistSongs(id)
				} else {
					lists, err = p.GetUserPlaylists(page, limit)
				}
			}
		}
		if credential != "" {
			a.mu.Lock()
			defer a.mu.Unlock()
			if version != a.version[s] {
				fail(c, 403, "账号或授权已变更，请重试")
				return
			}
		}
		if err != nil {
			if detail {
				fail(c, 502, "无法读取该歌单，请检查平台、ID 或权限")
			} else {
				fail(c, 502, "无法读取个人歌单，请检查登录状态和歌单读取权限")
			}
			return
		}
		if !detail {
			sendPlaylists(c, s, lists, page, limit, true)
			return
		}
		for i := range songs {
			songs[i].Source = s
			songs[i].Extra = nil
			songs[i].URL = ""
		}
		if songs == nil {
			songs = []model.Song{}
		}
		success(c, songs)
	}
}
