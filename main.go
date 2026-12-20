package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"embed"
	"flag"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/guohuiyuan/go-music-api/handler"
	"github.com/guohuiyuan/go-music-api/service"
)

//go:embed web/* lx/music.js
var assets embed.FS

func main() {
	port := flag.Int("port", 1201, "Loopback port")
	plugin := flag.String("plugin", "", "Magpie plugin installation directory")
	child := flag.Bool("child", false, "Stop when the plugin host closes stdin")
	home, _ := os.UserHomeDir()
	dir := flag.String("downloads", filepath.Join(home, "Music", "Magpie"), "Audio destination")
	quality := flag.String("quality", "auto", "Default playback quality")
	flag.Parse()
	if *port < 1 || *port > 65535 || !filepath.IsAbs(*dir) {
		log.Fatal("invalid port or download directory")
	}
	addr := fmt.Sprintf("127.0.0.1:%d", *port)
	listener, err := net.Listen("tcp4", addr)
	if err != nil {
		log.Fatal(err)
	}
	gin.SetMode(gin.ReleaseMode)
	http.DefaultTransport = accountTransport{base: http.DefaultTransport}
	http.DefaultClient.Timeout = 30 * time.Second
	panel := newSettings(addr, *dir, *quality)
	panel.save = magpieWriter(*plugin)
	server := &http.Server{Handler: musicRoutes(addr, panel, newAccounts(localVault())), ReadHeaderTimeout: 5 * time.Second, IdleTimeout: 45 * time.Second, WriteTimeout: 5 * time.Minute, MaxHeaderBytes: 32768}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if *child {
		go func() { _, _ = io.Copy(io.Discard, os.Stdin); stop() }()
	}
	go func() { <-ctx.Done(); _ = server.Close() }()
	log.Printf("Music listening at http://%s", addr)
	if err := server.Serve(listener); err != nil && err != http.ErrServerClosed {
		log.Fatal(err)
	}
}

func success(c *gin.Context, data any) {
	c.JSON(200, gin.H{"code": 200, "msg": "success", "data": data})
}
func fail(c *gin.Context, code int, msg string) {
	c.AbortWithStatusJSON(code, gin.H{"code": code, "msg": msg})
}

func routes(addr, dir, quality string) http.Handler {
	return configuredRoutes(addr, dir, quality, nil)
}

func configuredRoutes(addr, dir, quality string, accounts *accounts) http.Handler {
	return musicRoutes(addr, newSettings(addr, dir, quality), accounts)
}

func musicRoutes(addr string, panel *settingsPanel, accounts *accounts) http.Handler {
	dir, quality := panel.current.DownloadDir, panel.current.Quality
	r := gin.New()
	// A sandboxed Magpie page has an opaque origin. Only a page served by
	// this process can read its random token. Never enable CORS on the HTML.
	pageKey := rand.Text()
	local := "http://" + addr
	r.Use(gin.CustomRecoveryWithWriter(io.Discard, func(c *gin.Context, _ any) { fail(c, 502, "平台请求失败") }))
	r.Use(func(c *gin.Context) {
		origin := c.GetHeader("Origin")
		// A settings page on the previous loopback port can only probe readiness.
		if c.Request.Host == addr && c.Request.Method == "GET" && c.Request.URL.Path == "/healthz" {
			if u, e := url.Parse(origin); origin == "null" || (e == nil && u.Scheme == "http" && u.Hostname() == "127.0.0.1" && u.User == nil && u.Port() != "") {
				c.Header("Access-Control-Allow-Origin", origin)
				c.Header("Cache-Control", "no-store")
				c.Next()
				return
			}
		}
		if c.Request.Host != addr || origin != "" && origin != local && origin != "null" {
			fail(c, 403, "仅限本机同源访问")
			return
		}
		if origin == "null" && strings.HasPrefix(c.Request.URL.Path, "/api/v1/") {
			if c.Request.Method == "OPTIONS" {
				c.Header("Access-Control-Allow-Origin", "null")
				c.Header("Access-Control-Allow-Methods", "GET, POST")
				c.Header("Access-Control-Allow-Headers", "Content-Type, X-Music-Client")
				c.AbortWithStatus(204)
				return
			}
			c.Header("Access-Control-Allow-Origin", "null")
			if c.GetHeader("X-Music-Client") != pageKey {
				fail(c, 403, "请重新打开音乐页面")
				return
			}
		}
		if c.Request.Method == "POST" && c.GetHeader("X-Music-Client") != pageKey && c.GetHeader("X-Music-Client") != "local" {
			fail(c, 403, "缺少本地下载请求标识")
			return
		}
		c.Header("Referrer-Policy", "no-referrer")
		c.Header("X-Content-Type-Options", "nosniff")
		c.Header("Cache-Control", "no-store")
		c.Header("Content-Security-Policy", "default-src 'self' "+local+"; connect-src 'self' http://127.0.0.1:*; img-src 'self' https: data:; object-src 'none'; base-uri 'none'; form-action 'none'")
		c.Next()
	})
	r.GET("/healthz", func(c *gin.Context) { c.JSON(200, gin.H{"service": "magpie-plugin-music", "pid": os.Getpid()}) })
	panel.register(r, pageKey)
	newLX("lx.json").register(r, local, pageKey)
	if accounts != nil {
		accounts.register(r, pageKey)
	}
	for path, contentType := range map[string]string{"index.html": "text/html; charset=utf-8", "app.js": "text/javascript", "accounts.js": "text/javascript", "settings.js": "text/javascript", "lx-panel.js": "text/javascript", "style.css": "text/css"} {
		route := "/" + path
		if path == "index.html" {
			route = "/"
		}
		data, err := assets.ReadFile("web/" + path)
		if err != nil {
			panic(err)
		}
		if path == "index.html" {
			data = bytes.Replace(data, []byte("{{pageKey}}"), []byte(pageKey), 1)
		}
		r.GET(route, func(c *gin.Context) { c.Data(200, contentType, data) })
	}
	api := r.Group("/api/v1", validate)
	api.GET("/platforms", func(c *gin.Context) {
		rows := []gin.H{}
		for _, s := range service.GetAllSourceNames() {
			rows = append(rows, gin.H{"id": s, "name": service.GetSourceDescription(s), "charts": slices.Contains(service.GetTopListSourceNames(), s), "albums": slices.Contains(service.GetAlbumSourceNames(), s)})
		}
		success(c, gin.H{"platforms": rows, "quality": quality})
	})
	api.GET("/music/search", search)
	api.GET("/music/qualities", handler.GetAudioQualities)
	api.GET("/music/url", handler.GetMusicUrl)
	api.GET("/music/stream", handler.StreamMusic)
	api.GET("/music/lyric", handler.GetLyric)
	api.GET("/music/lyric/file", handler.DownloadLyricFile)
	api.GET("/playlist/detail", handler.GetPlaylistDetail)
	api.GET("/playlist/recommend", handler.GetRecommendPlaylists)
	api.GET("/album/detail", handler.GetAlbumDetail)
	api.GET("/ranking/toplists", handler.GetTopLists)
	api.GET("/ranking/toplist", handler.GetTopListSongs)
	api.GET("/ranking/hot", handler.GetHotSongs)
	api.POST("/music/download", saveTrack(addr, dir))
	api.GET("/downloads", listTracks(dir))
	return r
}

func shareURL(s string) bool {
	u, err := url.Parse(s)
	if err != nil || u.User != nil || u.Port() != "" {
		return false
	}
	host := strings.ToLower(u.Hostname())
	for _, d := range strings.Fields("music.163.com 163cn.tv y.qq.com qqmusic.qq.com kugou.com kuwo.cn migu.cn douyin.com qishui.com music.apple.com itunes.apple.com open.spotify.com 91q.com joox.com bilibili.com b23.tv jamendo.com") {
		if host == d || strings.HasSuffix(host, "."+d) {
			return true
		}
	}
	return false
}

func validate(c *gin.Context) {
	q, err := url.ParseQuery(c.Request.URL.RawQuery)
	if err != nil || len(c.Request.URL.RawQuery) > 8192 {
		fail(c, 400, "查询参数无效")
		return
	}
	for k, v := range q {
		if (k != "sources" && len(v) > 1) || len(v) > 13 || slices.Contains([]string{"extra", "url", "cover", "link", "ext"}, k) {
			fail(c, 400, "不支持该参数")
			return
		}
	}
	for _, s := range append(q["sources"], q["source"]...) {
		if !slices.Contains(service.GetAllSourceNames(), s) {
			fail(c, 400, "未知音乐平台")
			return
		}
	}
	switch c.FullPath() {
	case "/api/v1/music/search":
		term := strings.TrimSpace(q.Get("q"))
		if term == "" {
			term = strings.TrimSpace(q.Get("keyword"))
		}
		if term == "" || len(term) > 1024 || !slices.Contains([]string{"", "song", "album", "playlist"}, q.Get("type")) {
			fail(c, 400, "请输入关键词并选择有效类型")
			return
		}
		lower := strings.ToLower(term)
		if (strings.HasPrefix(lower, "http://") || strings.HasPrefix(lower, "https://")) && !shareURL(term) {
			fail(c, 400, "不支持该链接")
			return
		}
	case "/api/v1/music/url", "/api/v1/music/lyric", "/api/v1/music/lyric/file", "/api/v1/music/stream", "/api/v1/music/download", "/api/v1/playlist/detail", "/api/v1/album/detail", "/api/v1/ranking/toplist":
		id := q.Get("id")
		if c.FullPath() == "/api/v1/ranking/toplist" && id == "" {
			id = q.Get("toplist_id")
		}
		if strings.TrimSpace(id) == "" || len(id) > 512 || strings.ContainsAny(id, "/\\?#\r\n") || q.Get("source") == "" {
			fail(c, 400, "请提供有效的平台和 ID")
			return
		}
	}
	c.Next()
}
