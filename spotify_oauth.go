package main

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"regexp"
	"runtime"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
)

const (
	spotifyScope      = "playlist-read-private"
	spotifyCallback   = "/oauth/spotify/callback"
	spotifyClientFile = "spotify-client.json"
	spotifyTTL        = 5 * time.Minute
)

var spotifyClientPattern = regexp.MustCompile("^[A-Za-z0-9]{32}$")

// Only the short-lived polling handle is returned to the Music page. The
// browser gets a separate one-use launch URL. Neither can stand in for state.
type spotifyLogin struct {
	id, launch, state, verifier string
	client, redirect, status    string
	expires                     time.Time
}

func openSpotifyBrowser(link string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
	defer cancel()
	// link is constructed locally and the executable is fixed. Never run a shell.
	return exec.CommandContext(ctx, "/usr/bin/open", link).Run()
}
func activateMagpie() {
	if runtime.GOOS != "darwin" {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = exec.CommandContext(ctx, "/usr/bin/open", "-b", "com.yetone.magpie").Run()
}

func (a *accounts) registerSpotifyOAuth(r *gin.Engine, g *gin.RouterGroup) {
	oauth := g.Group("/spotify/oauth")
	oauth.GET("", a.spotifyConfig)
	oauth.POST("/dashboard", func(c *gin.Context) {
		if a.openOAuth("https://developer.spotify.com/dashboard") != nil {
			fail(c, 503, "无法打开浏览器，请手动访问 developer.spotify.com/dashboard")
			return
		}
		success(c, gin.H{"opened": true})
	})
	oauth.POST("/start", a.spotifyStart)
	oauth.POST("/poll", a.spotifyPoll)
	oauth.POST("/cancel", a.spotifyCancel)
	r.GET("/oauth/spotify/launch/:nonce", a.spotifyLaunch)
	r.GET(spotifyCallback, a.spotifyCallback)
	r.GET("/oauth/spotify/result/:outcome", spotifyResult)
}

func redirectURI(c *gin.Context) string {
	// The global loopback middleware validates Host against our listener.
	return "http://" + c.Request.Host + spotifyCallback
}
func (a *accounts) spotifyConfig(c *gin.Context) {
	a.mu.Lock()
	id := decodeGrant(a.manual["spotify"]).ClientID
	a.mu.Unlock()
	if !spotifyClientPattern.MatchString(id) {
		id = ""
		if data, err := os.ReadFile(spotifyClientFile); err == nil {
			_ = json.Unmarshal(data, &id)
		}
		if !spotifyClientPattern.MatchString(id) {
			id = ""
		}
	}
	success(c, gin.H{"client_id": id, "redirect_uri": redirectURI(c)})
}

func (s *spotifyLogin) finish(status string) {
	s.status = status
	s.state, s.launch, s.verifier = "", "", ""
}
func (s *spotifyLogin) live() bool {
	if s == nil {
		return false
	}
	if time.Now().After(s.expires) {
		if s.status == "waiting" || s.status == "exchanging" {
			s.finish("expired")
		}
		return false
	}
	return true
}
func (a *accounts) spotifyStart(c *gin.Context) {
	var in struct {
		Client string `json:"client_id"`
	}
	if c.ShouldBindJSON(&in) != nil || !spotifyClientPattern.MatchString(in.Client) {
		fail(c, 400, "请填写 Spotify 应用的 32 位 Client ID")
		return
	}
	s := &spotifyLogin{id: rand.Text(), launch: rand.Text(), state: rand.Text(), verifier: rand.Text() + rand.Text(), client: in.Client, redirect: redirectURI(c), expires: time.Now().Add(spotifyTTL), status: "waiting"}
	link := "http://" + c.Request.Host + "/oauth/spotify/launch/" + s.launch
	a.mu.Lock()
	if a.info["spotify"].State == "locked" {
		a.mu.Unlock()
		fail(c, 503, "请先解锁钥匙串并重启插件")
		return
	}
	a.spotifyLogin = s
	a.mu.Unlock()
	// Never put the verifier, code or tokens on a command line.
	if a.openOAuth(link) != nil {
		a.mu.Lock()
		if a.spotifyLogin == s {
			a.spotifyLogin = nil
		}
		a.mu.Unlock()
		fail(c, 503, "无法打开系统浏览器，请检查默认浏览器后重试")
		return
	}
	success(c, gin.H{"id": s.id, "expires_in": int(spotifyTTL.Seconds())})
}
func (a *accounts) spotifyLaunch(c *gin.Context) {
	a.mu.Lock()
	defer a.mu.Unlock()
	s := a.spotifyLogin
	if !s.live() || s.status != "waiting" || s.launch == "" || subtle.ConstantTimeCompare([]byte(c.Param("nonce")), []byte(s.launch)) != 1 {
		c.Redirect(http.StatusSeeOther, "/oauth/spotify/result/invalid")
		return
	}
	s.launch = ""
	digest := sha256.Sum256([]byte(s.verifier))
	q := url.Values{
		"response_type": {"code"}, "client_id": {s.client}, "redirect_uri": {s.redirect},
		"state": {s.state}, "scope": {spotifyScope}, "show_dialog": {"true"},
		"code_challenge_method": {"S256"}, "code_challenge": {base64.RawURLEncoding.EncodeToString(digest[:])},
	}
	c.Redirect(http.StatusSeeOther, "https://accounts.spotify.com/authorize?"+q.Encode())
}
func (a *accounts) spotifyPoll(c *gin.Context) {
	var in struct {
		ID string `json:"id"`
	}
	if c.ShouldBindJSON(&in) != nil || in.ID == "" {
		fail(c, 400, "缺少授权会话")
		return
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	s := a.spotifyLogin
	if s == nil || s.id != in.ID {
		fail(c, 409, "本次登录已取消或已被新的登录替代")
		return
	}
	s.live()
	success(c, gin.H{"status": s.status})
}
func (a *accounts) spotifyCancel(c *gin.Context) {
	var in struct {
		ID string `json:"id"`
	}
	if c.ShouldBindJSON(&in) != nil || in.ID == "" {
		fail(c, 400, "缺少授权会话")
		return
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if s := a.spotifyLogin; s != nil && s.id == in.ID {
		a.spotifyLogin = nil
	}
	success(c, gin.H{"cancelled": true})
}

func (a *accounts) spotifyCallback(c *gin.Context) {
	// Redirect immediately to a clean local URL. Do not reflect query data,
	// Spotify error descriptions, codes or tokens into HTML or browser storage.
	outcome := a.completeSpotify(c)
	c.Redirect(http.StatusSeeOther, "/oauth/spotify/result/"+outcome)
	if outcome == "saved" && a.returnToMagpie != nil {
		go a.returnToMagpie()
	}
}
func (a *accounts) completeSpotify(c *gin.Context) string {
	if len(c.Request.URL.RawQuery) > 8192 {
		return "invalid"
	}
	q, err := url.ParseQuery(c.Request.URL.RawQuery)
	if err != nil || len(q["state"]) != 1 || q.Get("state") == "" {
		return "invalid"
	}
	a.mu.Lock()
	s := a.spotifyLogin
	if !s.live() || s.status != "waiting" || s.launch != "" || s.redirect != redirectURI(c) || subtle.ConstantTimeCompare([]byte(q.Get("state")), []byte(s.state)) != 1 {
		a.mu.Unlock()
		return "invalid"
	}
	if q.Has("error") || len(q["code"]) != 1 || strings.TrimSpace(q.Get("code")) == "" {
		state := "invalid"
		if q.Get("error") == "access_denied" {
			state = "cancelled"
		}
		s.finish(state)
		a.mu.Unlock()
		return state
	}
	form := url.Values{"grant_type": {"authorization_code"}, "code": {q.Get("code")}, "client_id": {s.client}, "redirect_uri": {s.redirect}, "code_verifier": {s.verifier}}
	s.finish("exchanging")
	a.mu.Unlock()

	grant := spotifyGrant{ClientID: s.client}
	state := grant.requestTokens(c.Request.Context(), form)
	a.mu.Lock()
	defer a.mu.Unlock()
	// A newer attempt, manual login, logout, timeout or cancellation must win,
	// including while Spotify is exchanging the code.
	if a.spotifyLogin != s || !s.live() {
		return "invalid"
	}
	if state != "saved" {
		s.finish(state)
		return state
	}
	raw := grant.encode()
	if a.store.put("spotify", raw) != nil {
		s.finish("unsaved")
		return s.status
	}
	a.manual["spotify"] = raw
	a.pendingSave = false
	a.spotifyIdentity++
	a.version["spotify"]++
	a.info["spotify"] = accountInfo{Source: "spotify", State: "saved", AutoRefresh: true}
	// The public app ID can be reused after sign-out. The grant itself lives
	// only in the Keychain. The ID is also recoverable from a saved grant.
	_ = writeOptions(spotifyClientFile, s.client)
	s.finish("saved")
	return s.status
}
func spotifyResult(c *gin.Context) {
	text := "授权未完成，请回到 Magpie 的账号管理中重试。"
	switch c.Param("outcome") {
	case "saved":
		text = "Spotify 授权成功，已保存到本机钥匙串。可以关闭此页并返回 Magpie。"
	case "cancelled":
		text = "已取消 Spotify 授权，原账号未更改。"
	case "unsaved":
		text = "钥匙串写入失败，请解锁后回到 Magpie 重试。"
	}
	c.Header("Content-Security-Policy", "default-src 'none'; frame-ancestors 'none'; base-uri 'none'; form-action 'none'")
	c.Data(200, "text/html; charset=utf-8", []byte(`<!doctype html><html lang="zh-CN"><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><meta name="color-scheme" content="light dark"><title>Spotify · Music for Magpie</title><main><h1>Music · Spotify</h1><p>`+text+`</p></main></html>`))
}
