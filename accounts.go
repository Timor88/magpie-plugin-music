package main

import (
	"crypto/rand"
	"crypto/sha256"
	"fmt"
	"net/http"
	"os"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/guohuiyuan/go-music-api/service"
	"github.com/guohuiyuan/music-lib/model"
)

var accountSources = []string{"netease", "qq", "kugou", "bilibili"}

type vault interface {
	get(string) (string, error)
	put(string, string) error
}
type loginSession struct {
	id, key string
	scan    scanner
	expires int64
	busy    bool
}
type accountInfo struct {
	Source string `json:"source"`
	State  string `json:"state"`
	VIP    *bool  `json:"vip,omitempty"`
}
type accounts struct {
	mu         sync.Mutex
	store      vault
	info       map[string]accountInfo
	pending    map[string]*loginSession
	scannerFor func(string) scanner
}

func localVault() vault {
	dir, err := os.Getwd()
	if err != nil {
		panic(err)
	}
	id := sha256.Sum256([]byte(dir))
	return keychainVault(fmt.Sprintf("magpie.music.%x", id[:12]))
}
func newAccounts(store vault) *accounts {
	a := &accounts{store: store, info: map[string]accountInfo{}, pending: map[string]*loginSession{}, scannerFor: newScanner}
	for _, s := range accountSources {
		v, err := store.get(s)
		state := "off"
		if err != nil {
			state = "locked"
			v = ""
		} else if v != "" {
			state = "saved"
		}
		service.CM.SetAll(map[string]string{s: v})
		a.info[s] = accountInfo{Source: s, State: state}
	}
	return a
}

func (a *accounts) register(r *gin.Engine, key string) {
	g := r.Group("/api/v1/accounts", func(c *gin.Context) {
		// The public REST/MCP client marker is deliberately insufficient here.
		if c.GetHeader("X-Music-Client") != key {
			fail(c, 403, "请刷新 Music 页面")
			return
		}
		s := c.Param("source")
		if s != "" && !slices.Contains(accountSources, s) {
			fail(c, 404, "不支持该平台")
			return
		}
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 1024)
		c.Next()
	})
	g.GET("", func(c *gin.Context) {
		a.mu.Lock()
		list := make([]accountInfo, 0, len(accountSources))
		for _, s := range accountSources {
			list = append(list, a.info[s])
		}
		a.mu.Unlock()
		success(c, list)
	})
	g.POST("/:source/start", a.start)
	g.POST("/:source/poll", a.poll)
	g.POST("/:source/cancel", a.cancel)
	g.POST("/:source/check", a.check)
	g.POST("/:source/logout", a.logout)
}

func (a *accounts) start(c *gin.Context) {
	s := c.Param("source")
	var input struct {
		Method string `json:"method"`
	}
	if c.ShouldBindJSON(&input) != nil || (input.Method != s && !(s == "qq" && input.Method == "qq_wx")) {
		fail(c, 400, "扫码方式无效")
		return
	}
	session := &loginSession{id: rand.Text(), scan: a.scannerFor(input.Method)}
	a.mu.Lock()
	a.pending[s] = session
	a.mu.Unlock()
	created, err := session.scan.CreateQRLogin()
	var img string
	if err == nil && created != nil && created.Key != "" {
		img, err = qrImage(c.Request.Context(), input.Method, created)
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.pending[s] != session {
		fail(c, 409, "登录已取消")
		return
	}
	if err != nil || img == "" || created.ExpiresAt <= time.Now().Unix() || c.Request.Context().Err() != nil {
		delete(a.pending, s)
		fail(c, 502, "平台没有返回可用的二维码，请稍后重试")
		return
	}
	session.key = created.Key
	session.expires = min(created.ExpiresAt, time.Now().Unix()+300)
	// Capture only the opaque ID so a cancelled session can be collected now.
	id := session.id
	time.AfterFunc(time.Until(time.Unix(session.expires, 0)), func() {
		a.mu.Lock()
		defer a.mu.Unlock()
		if current := a.pending[s]; current != nil && current.id == id {
			delete(a.pending, s)
		}
	})
	success(c, gin.H{"id": id, "image": img, "expires": session.expires})
}

func requestID(c *gin.Context) string {
	var req struct {
		ID string `json:"id"`
	}
	if c.ShouldBindJSON(&req) != nil {
		return ""
	}
	return req.ID
}
func (a *accounts) cancel(c *gin.Context) {
	s, id := c.Param("source"), requestID(c)
	a.mu.Lock()
	if p := a.pending[s]; p != nil && p.id == id {
		delete(a.pending, s)
	}
	a.mu.Unlock()
	success(c, gin.H{"status": "cancelled"})
}

func (a *accounts) poll(c *gin.Context) {
	s, id := c.Param("source"), requestID(c)
	a.mu.Lock()
	p := a.pending[s]
	if p == nil || p.id != id || p.expires <= time.Now().Unix() {
		a.mu.Unlock()
		success(c, gin.H{"status": "expired"})
		return
	}
	if p.busy {
		a.mu.Unlock()
		fail(c, 409, "正在检查扫码状态")
		return
	}
	p.busy = true
	a.mu.Unlock()
	result, err := p.scan.CheckQRLogin(p.key)
	a.mu.Lock()
	defer a.mu.Unlock()
	p.busy = false
	// A cancelled, superseded or expired poll must never restore a session.
	if a.pending[s] != p || p.expires <= time.Now().Unix() || c.Request.Context().Err() != nil {
		success(c, gin.H{"status": "expired"})
		return
	}
	if err != nil || result == nil {
		fail(c, 502, "暂时无法查询扫码状态")
		return
	}
	status := result.Status
	switch status {
	case model.QRLoginStatusScanned, model.QRLoginStatusWaiting:
	case model.QRLoginStatusSuccess:
		delete(a.pending, s)
		cookie := strings.TrimSpace(result.Cookie)
		if !validCookie(s, cookie) {
			fail(c, 502, "平台未返回有效登录信息，请重新扫码")
			return
		}
		if err := a.store.put(s, cookie); err != nil {
			fail(c, 503, "钥匙串写入失败，本次登录未保存")
			return
		}
		service.CM.SetAll(map[string]string{s: cookie})
		a.info[s] = accountInfo{Source: s, State: "authorized"}
	case model.QRLoginStatusExpired:
		delete(a.pending, s)
	default:
		status = model.QRLoginStatusFailed
		delete(a.pending, s)
	}
	// Upstream result also contains secrets, token metadata and raw errors.
	success(c, gin.H{"status": status})
}

func validCookie(source, raw string) bool {
	if raw == "" || strings.ContainsAny(raw, "\r\n") {
		return false
	}
	req := http.Request{Header: http.Header{"Cookie": {raw}}}
	keys := map[string]bool{}
	for _, v := range req.Cookies() {
		if v.Value != "" {
			keys[strings.ToLower(v.Name)] = true
		}
	}
	switch source {
	case "netease":
		return keys["music_u"]
	case "qq":
		return keys["qm_keyst"] || keys["qqmusic_key"] || keys["musickey"]
	case "kugou":
		return keys["token"] && keys["userid"]
	case "bilibili":
		return keys["sessdata"]
	}
	return false
}
func (a *accounts) logout(c *gin.Context) {
	s := c.Param("source")
	a.mu.Lock()
	defer a.mu.Unlock()
	delete(a.pending, s)
	if err := a.store.put(s, ""); err != nil {
		fail(c, 503, "无法移除钥匙串中的凭据，请解锁后重试")
		return
	}
	service.CM.SetAll(map[string]string{s: ""})
	a.info[s] = accountInfo{Source: s, State: "off"}
	success(c, a.info[s])
}

func (a *accounts) check(c *gin.Context) {
	s := c.Param("source")
	cookie := service.CM.Get(s)
	if cookie == "" {
		fail(c, 409, "请先登录")
		return
	}
	info := probeAccount(c.Request.Context(), s, cookie)
	a.mu.Lock()
	defer a.mu.Unlock()
	if service.CM.Get(s) != cookie {
		fail(c, 409, "账号已变更")
		return
	}
	a.info[s] = info
	success(c, info)
}
