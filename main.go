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
	mcpStdin := flag.Bool("mcp-stdin", false, "Read the plugin session key from stdin")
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
	accounts := newAccounts(localVault())
	accounts.web = installedSpotifyWeb()
	if panel.save != nil {
		accounts.returnToMagpie = activateMagpie
	}
	if *child && *mcpStdin {
		var key [64]byte
		if _, err := io.ReadFull(os.Stdin, key[:]); err != nil {
			return
		}
		accounts.mcpKey = string(key[:])
	}
	server := &http.Server{Handler: musicRoutes(addr, panel, accounts), ReadHeaderTimeout: 5 * time.Second, IdleTimeout: 45 * time.Second, WriteTimeout: 5 * time.Minute, MaxHeaderBytes: 32768}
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
	glassHash, _ := assets.ReadFile("web/glass.csp")
	sources := newSources("sources.json")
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
			c.Header("Access-Control-Expose-Headers", "X-Music-Failed-Sources")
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
		c.Header("Content-Security-Policy", "default-src 'self' "+local+"; style-src 'self' "+local+" 'sha256-"+string(glassHash)+"'; connect-src 'self' http://127.0.0.1:*; img-src 'self' https: data:; object-src 'none'; base-uri 'none'; form-action 'none'")
		c.Next()
	})
	r.GET("/healthz", func(c *gin.Context) { c.JSON(200, gin.H{"service": "magpie-plugin-music", "pid": os.Getpid()}) })
	panel.register(r, pageKey)
	newLX("lx.json").register(r, local, pageKey)
	if accounts != nil {
		accounts.register(r, pageKey)
	}
	files := map[string]string{"index.html": "text/html; charset=utf-8", "style.css": "text/css", "theme.css": "text/css"}
	for _, name := range []string{"app", "accounts", "settings", "lx-panel", "platforms", "playlists", "sources"} {
		files[name+".js"] = "text/javascript"
	}
	if len(glassHash) > 0 {
		files["glass.js"] = "text/javascript"
		files["glass.css"] = "text/css"
	}
	for path, contentType := range files {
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
	api.GET("/platforms", listPlatforms(quality, sources))
	api.POST("/sources", sources.save(pageKey))
	api.GET("/music/resolve", func(c *gin.Context) { resolveLink(c, strings.TrimSpace(c.Query("q")), c.Query("type"), false) })
	api.GET("/music/search", sources.defaults(nil), search)
	api.GET("/music/qualities", handler.GetAudioQualities)
	api.GET("/music/url", handler.GetMusicUrl)
	api.GET("/music/stream", handler.StreamMusic)
	api.GET("/music/lyric", handler.GetLyric)
	api.GET("/music/lyric/file", handler.DownloadLyricFile)
	api.GET("/playlist/categories", playlistCategories)
	api.GET("/playlist/category", new(publicPages).categoryPlaylists)
	api.GET("/playlist/user", accounts.personal(pageKey, false))
	api.GET("/playlist/detail", accounts.personal(pageKey, true))
	api.GET("/playlist/recommend", sources.defaults(service.GetRecommendSourceNames), recommendations)
	api.GET("/album/detail", handler.GetAlbumDetail)
	api.GET("/ranking/toplists", sources.defaults(service.GetTopListSourceNames), handler.GetTopLists)
	api.GET("/ranking/toplist", handler.GetTopListSongs)
	api.GET("/ranking/hot", handler.GetHotSongs)
	api.POST("/music/download", saveTrack(addr, dir))
	api.GET("/downloads", listTracks(dir))
	return r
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
	case "/api/v1/music/resolve":
		if len(q.Get("q")) > 1024 || !slices.Contains([]string{"", "auto", "song", "playlist", "album"}, q.Get("type")) || shareSource(strings.TrimSpace(q.Get("q"))) == "" {
			fail(c, 400, "请输入有效的音乐分享链接和类型")
			return
		}
	case "/api/v1/music/search":
		term := strings.TrimSpace(q.Get("q"))
		if term == "" {
			term = strings.TrimSpace(q.Get("keyword"))
		}
		if term == "" || len(term) > 1024 || !slices.Contains([]string{"", "song", "album", "playlist"}, q.Get("type")) {
			fail(c, 400, "请输入关键词并选择有效类型")
			return
		}

		if isLink(term) && shareSource(term) == "" {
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
