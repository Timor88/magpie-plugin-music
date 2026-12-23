package main

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/guohuiyuan/go-music-api/handler"
	"github.com/guohuiyuan/go-music-api/service"
	"github.com/guohuiyuan/music-lib/kugou"
	"github.com/guohuiyuan/music-lib/kuwo"
	"github.com/guohuiyuan/music-lib/migu"
	"github.com/guohuiyuan/music-lib/model"
	"github.com/guohuiyuan/music-lib/netease"
	"github.com/guohuiyuan/music-lib/qq"
)

var lxPlatforms = map[string]string{"wy": "netease", "tx": "qq", "kw": "kuwo", "kg": "kugou", "mg": "migu"}
var lxLevels = []string{"128k", "320k", "flac", "flac24bit"}
var lxQualities = []string{"standard", "high", "lossless", "hires"}
var lxID = regexp.MustCompile(`^[a-zA-Z0-9]{1,64}$`)
var lxHash = regexp.MustCompile(`^[a-fA-F0-9]{32}$`)
var lxNumber = regexp.MustCompile(`^[0-9]{1,24}$`)
var lxRange = regexp.MustCompile(`^bytes=([0-9]{1,18}-[0-9]{0,18}|-[0-9]{1,18})$`)

type lxOptions struct {
	Sources  []string `json:"sources"`
	Fallback bool     `json:"fallback"`
}
type lxTicket struct {
	target, source, quality string
	expiry                  time.Time
	account                 [32]byte
}
type lxStats struct {
	Requests int    `json:"requests"`
	Streams  int    `json:"streams"`
	Ranges   int    `json:"ranges"`
	Bytes    int64  `json:"bytes"`
	Source   string `json:"source"`
	Quality  string `json:"quality"`
	State    string `json:"state"`
}
type lxBridge struct {
	mu      sync.Mutex
	path    string
	options lxOptions
	tickets map[string]lxTicket
	stats   lxStats
	slots   chan struct{}
	resolve func(url.Values, bool, string) (string, string, error)
	client  *http.Client
}

func newLX(path string) *lxBridge {
	b := &lxBridge{path: path, options: lxOptions{[]string{"wy", "tx", "kw", "kg", "mg"}, true}, tickets: make(map[string]lxTicket), slots: make(chan struct{}, 6), resolve: lxResolve}
	if path != "" {
		var opt lxOptions
		if raw, e := os.ReadFile(path); e == nil && json.Unmarshal(raw, &opt) == nil && opt.valid() {
			b.options = opt
		}
	}
	b.client = &http.Client{Timeout: 4 * time.Minute, CheckRedirect: func(r *http.Request, via []*http.Request) error {
		if len(via) > 5 || !lxMediaHost(r.URL) {
			return http.ErrUseLastResponse
		}
		r.Header.Del("Cookie")
		return nil
	}}
	return b
}

func (o lxOptions) valid() bool {
	if o.Sources == nil || len(o.Sources) > len(lxPlatforms) {
		return false
	}
	for i, k := range o.Sources {
		if lxPlatforms[k] == "" || slices.Contains(o.Sources[:i], k) {
			return false
		}
	}
	return true
}
func (b *lxBridge) write(opt lxOptions) error { return writeOptions(b.path, opt) }
func writeOptions(path string, opt any) error {
	if path == "" {
		return errors.New("missing settings file")
	}
	raw, _ := json.Marshal(opt)
	f, err := os.CreateTemp(filepath.Dir(path), ".music-*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.Write(raw)
	if e := f.Close(); err == nil {
		err = e
	}
	if err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}
func (b *lxBridge) register(r *gin.Engine, base, key string) {
	g := r.Group("/api/v1/lx", func(c *gin.Context) {
		if c.GetHeader("X-Music-Client") != key {
			fail(c, 403, "请刷新 Music 页面")
			return
		}
		c.Next()
	})
	g.GET("", func(c *gin.Context) {
		b.mu.Lock()
		defer b.mu.Unlock()
		success(c, gin.H{"options": b.options, "stats": b.stats, "url": base + "/lx/music.js"})
	})
	g.POST("", func(c *gin.Context) {
		d := json.NewDecoder(http.MaxBytesReader(c.Writer, c.Request.Body, 1024))
		d.DisallowUnknownFields()
		var opt lxOptions
		if d.Decode(&opt) != nil || d.Decode(new(any)) != io.EOF || !opt.valid() {
			fail(c, 400, "音源设置无效")
			return
		}
		b.mu.Lock()
		defer b.mu.Unlock()
		if b.write(opt) != nil {
			fail(c, 500, "无法保存洛雪设置")
			return
		}
		b.options = opt
		clear(b.tickets)
		success(c, opt)
	})
	script := func() []byte {
		b.mu.Lock()
		opts := b.options
		b.mu.Unlock()
		if len(opts.Sources) == 0 {
			return nil
		}
		sources := map[string]any{}
		for _, s := range opts.Sources {
			levels := lxLevels
			if s == "tx" {
				levels = levels[:3]
			}
			sources[s] = gin.H{"name": service.GetSourceDescription(lxPlatforms[s]), "type": "music", "actions": []string{"musicUrl"}, "qualitys": levels}
		}
		data, _ := assets.ReadFile("lx/music.js")
		spec, _ := json.Marshal(sources)
		data = bytes.Replace(data, []byte("__LX_BASE__"), []byte(base), 1)
		data = bytes.Replace(data, []byte("__LX_SOURCES__"), spec, 1)
		return data
	}
	g.POST("/export", func(c *gin.Context) {
		data := script()
		if data == nil {
			fail(c, 409, "请先启用平台并保存")
			return
		}
		home, err := os.UserHomeDir()
		if err != nil {
			fail(c, 500, "无法确定下载文件夹")
			return
		}
		folder := filepath.Join(home, "Downloads")
		if os.MkdirAll(folder, 0700) != nil {
			fail(c, 500, "无法访问下载文件夹")
			return
		}
		f, err := os.CreateTemp(folder, "magpie-music-*.js")
		if err != nil {
			fail(c, 500, "无法写入下载文件夹，可复制地址在线导入")
			return
		}
		_, err = f.Write(data)
		if e := f.Close(); e != nil || err != nil {
			os.Remove(f.Name())
			fail(c, 500, "保存失败")
			return
		}
		success(c, gin.H{"name": filepath.Base(f.Name())})
	})
	r.GET("/lx/music.js", func(c *gin.Context) {
		data := script()
		if data == nil {
			fail(c, 409, "请先启用平台并保存")
			return
		}
		c.Header("Content-Disposition", `attachment; filename="magpie-music.js"`)
		c.Data(200, "application/javascript; charset=utf-8", data)
	})
	r.GET("/lx/v1/status", func(c *gin.Context) {
		b.mu.Lock()
		defer b.mu.Unlock()
		success(c, gin.H{"version": "0.3.0", "sources": b.options.Sources, "fallback": b.options.Fallback})
	})
	r.GET("/lx/v1/url", func(c *gin.Context) { b.issue(c, base) })
	r.GET("/lx/v1/stream/:ticket", b.stream)
	r.HEAD("/lx/v1/stream/:ticket", b.stream)
}

func lxValidQuery(q url.Values) bool {
	s, id := q.Get("source"), q.Get("id")
	if lxPlatforms[s] == "" || !lxID.MatchString(id) || !slices.Contains(lxLevels, q.Get("type")) {
		return false
	}
	if (s == "wy" || s == "kw") && !lxNumber.MatchString(id) || s == "kg" && !lxHash.MatchString(id) {
		return false
	}
	for k, v := range q {
		if len(v) != 1 || len(v[0]) > 384 || strings.ContainsAny(v[0], "\r\n\x00") {
			return false
		}
		switch k {
		case "id", "source", "type":
		case "128k", "320k", "flac", "flac24bit":
			if s != "kg" || !lxHash.MatchString(v[0]) {
				return false
			}
		case "audioId", "albumId":
			if s != "kg" || !lxNumber.MatchString(v[0]) {
				return false
			}
		case "name", "singer":
			if s != "mg" {
				return false
			}
		default:
			return false
		}
	}
	return true
}

func (b *lxBridge) issue(c *gin.Context, base string) {
	if c.GetHeader("X-Music-LX") != "1" || c.GetHeader("Origin") == "null" {
		fail(c, 403, "请通过洛雪音源请求")
		return
	}
	q, err := url.ParseQuery(c.Request.URL.RawQuery)
	if err != nil || !lxValidQuery(q) {
		fail(c, 400, "不支持的歌曲或音质参数")
		return
	}
	s := q.Get("source")
	b.mu.Lock()
	opt := b.options
	b.stats.Requests++
	b.stats.Source = s
	b.stats.State = "resolving"
	b.mu.Unlock()
	if !slices.Contains(opt.Sources, s) {
		fail(c, 403, "此平台已停用")
		return
	}
	select {
	case b.slots <- struct{}{}:
		defer func() { <-b.slots }()
	default:
		fail(c, 429, "请稍后重试")
		return
	}
	cookie := service.CM.Get(lxPlatforms[s])
	target, level, err := b.resolve(q, opt.Fallback, cookie)
	u, e := url.Parse(target)
	b.mu.Lock()
	defer b.mu.Unlock()
	if err != nil || e != nil || !lxMediaHost(u) {
		b.stats.State = "unavailable"
		fail(c, 404, "平台未提供可用的音频，请检查账号或更换音质")
		return
	}
	if !slices.Contains(b.options.Sources, s) || opt.Fallback != b.options.Fallback || cookie != service.CM.Get(lxPlatforms[s]) {
		fail(c, 409, "配置已变化，请重新播放")
		return
	}
	now := time.Now()
	for k, t := range b.tickets {
		if now.After(t.expiry) {
			delete(b.tickets, k)
		}
	}
	if len(b.tickets) >= 256 {
		var oldest string
		for k, t := range b.tickets {
			if oldest == "" || t.expiry.Before(b.tickets[oldest].expiry) {
				oldest = k
			}
		}
		delete(b.tickets, oldest)
	}
	token := rand.Text()
	b.tickets[token] = lxTicket{target, s, level, now.Add(30 * time.Minute), sha256.Sum256([]byte(cookie))}
	b.stats.State = "ready"
	b.stats.Quality = level
	success(c, gin.H{"url": base + "/lx/v1/stream/" + token, "quality": level})
}

func lxMediaHost(u *url.URL) bool {
	if u == nil || u.User != nil || (u.Scheme != "https" && u.Scheme != "http") || (u.Port() != "" && u.Port() != "443" && u.Port() != "80") {
		return false
	}
	host := strings.ToLower(u.Hostname())
	for _, domain := range []string{"music.126.net", "music.163.com", "qqmusic.qq.com", "qqmusic.com", "music.tc.qq.com", "kugou.com", "kuwo.cn", "migu.cn", "cmvideo.cn"} {
		if host == domain || strings.HasSuffix(host, "."+domain) {
			return true
		}
	}
	return false
}

func (b *lxBridge) stream(c *gin.Context) {
	b.mu.Lock()
	t, ok := b.tickets[c.Param("ticket")]
	b.mu.Unlock()
	if !ok || time.Now().After(t.expiry) || sha256.Sum256([]byte(service.CM.Get(lxPlatforms[t.source]))) != t.account {
		c.Status(410)
		return
	}
	rng := c.GetHeader("Range")
	if rng != "" && !lxRange.MatchString(rng) {
		c.Status(416)
		return
	}
	// GET is also used for HEAD, since some media hosts reject HEAD.
	req, err := http.NewRequestWithContext(c.Request.Context(), "GET", t.target, nil)
	if err != nil {
		c.Status(502)
		return
	}
	req.Header.Set("User-Agent", handler.UA_Common)
	req.Header.Set("Accept-Encoding", "identity")
	if rng != "" {
		req.Header.Set("Range", rng)
	}
	switch t.source {
	case "wy":
		req.Header.Set("Referer", handler.Ref_Netease)
	case "tx":
		req.Header.Set("Referer", "http://y.qq.com")
	case "mg":
		req.Header.Set("Referer", handler.Ref_Migu)
		req.Header.Set("User-Agent", handler.UA_Mobile)
	}
	resp, err := b.client.Do(req)
	if err != nil {
		c.Status(502)
		return
	}
	defer resp.Body.Close()
	ct := strings.ToLower(strings.Split(resp.Header.Get("Content-Type"), ";")[0])
	if resp.StatusCode == 416 {
		c.Header("Content-Range", resp.Header.Get("Content-Range"))
		c.Status(416)
		return
	}
	if (resp.StatusCode != 200 && resp.StatusCode != 206) || (!strings.HasPrefix(ct, "audio/") && ct != "application/octet-stream" && ct != "application/ogg" && ct != "video/mp4") {
		b.mu.Lock()
		b.stats.State = "failed"
		b.mu.Unlock()
		c.Status(502)
		return
	}
	for _, h := range []string{"Content-Type", "Content-Length", "Content-Range", "Accept-Ranges", "Last-Modified", "ETag"} {
		if v := resp.Header.Get(h); v != "" {
			c.Header(h, v)
		}
	}
	if resp.StatusCode == 206 {
		c.Header("Accept-Ranges", "bytes")
	}
	if c.GetHeader("Origin") == "null" {
		c.Header("Access-Control-Allow-Origin", "null")
	}
	c.Header("X-Audio-Quality", t.quality)
	c.Status(resp.StatusCode)
	if c.Request.Method == "HEAD" {
		return
	}
	b.mu.Lock()
	b.stats.Streams++
	if rng != "" {
		b.stats.Ranges++
	}
	b.stats.Source = t.source
	b.stats.Quality = t.quality
	b.stats.State = "streaming"
	b.mu.Unlock()
	n, _ := io.Copy(c.Writer, resp.Body)
	b.mu.Lock()
	b.stats.Bytes += n
	b.mu.Unlock()
}

type lxProvider interface {
	GetDownloadURLWithQuality(*model.Song, string) (string, error)
}

func lxResolve(q url.Values, fallback bool, cookie string) (string, string, error) {
	song := model.Song{ID: q.Get("id"), Source: lxPlatforms[q.Get("source")]}
	var api lxProvider
	switch song.Source {
	case "netease":
		api = netease.New(cookie)
	case "qq":
		api = qq.New(cookie)
	case "kuwo":
		api = kuwo.New(cookie)
	case "kugou":
		api = kugou.New(cookie)
		song.AlbumID = q.Get("albumId")
		song.Extra = map[string]string{"hash": song.ID, "album_audio_id": q.Get("audioId"), "file_hash": q.Get("128k"), "hq_hash": q.Get("320k"), "sq_hash": q.Get("flac"), "res_hash": q.Get("flac24bit")}
	case "migu":
		mg := migu.New(cookie)
		api = mg
		if len(song.ID) < 16 {
			name := strings.TrimSpace(q.Get("name"))
			if name == "" {
				return "", "", errors.New("missing title")
			}
			found := false
			for _, term := range []string{name, strings.TrimSpace(name + " " + q.Get("singer"))} {
				rows, _ := mg.Search(term)
				for _, item := range rows {
					if item.Extra["copyright_id"] == song.ID {
						song = item
						found = true
						break
					}
				}
				if found || q.Get("singer") == "" {
					break
				}
			}
			if !found {
				return "", "", errors.New("unmatched copyright ID")
			}
		}
	default:
		return "", "", errors.New("unknown provider")
	}
	return lxTryLevels(api, song, q, fallback)
}

func lxTryLevels(api lxProvider, song model.Song, q url.Values, fallback bool) (string, string, error) {
	for i := slices.Index(lxLevels, q.Get("type")); i >= 0; i-- {
		copy := song
		if song.Source == "kugou" && q.Get(lxLevels[i]) != "" {
			copy.ID = q.Get(lxLevels[i])
		}
		target, err := api.GetDownloadURLWithQuality(&copy, lxQualities[i])
		if err == nil && target != "" {
			return target, lxLevels[i], nil
		}
		if !fallback {
			break
		}
	}
	return "", "", errors.New("quality unavailable")
}
