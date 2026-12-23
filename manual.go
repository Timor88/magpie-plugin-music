package main

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
)

// Keep the refresh grant out of the platform library, REST responses and
// the global music cookie manager. Only the access token goes to playlists.
type spotifyGrant struct {
	Access   string `json:"access_token,omitempty"`
	Refresh  string `json:"refresh_token,omitempty"`
	ClientID string `json:"client_id,omitempty"`
	Secret   string `json:"client_secret,omitempty"`
	Expiry   int64  `json:"expires_at,omitempty"`
}

func (g spotifyGrant) encode() string {
	b, _ := json.Marshal(g)
	return string(b)
}
func decodeGrant(v string) spotifyGrant {
	var g spotifyGrant
	if json.Unmarshal([]byte(v), &g) != nil {
		return spotifyGrant{}
	}
	return g
}

var tokenChars = regexp.MustCompile("^[A-Za-z0-9._~+/=-]+$")

func validToken(v string) bool { return len(v) >= 16 && len(v) <= 8192 && tokenChars.MatchString(v) }
func (g spotifyGrant) valid() bool {
	if g.Refresh == "" {
		return g.ClientID == "" && g.Secret == "" && validToken(g.Access)
	}
	return validToken(g.Refresh) && len(g.ClientID) > 0 && len(g.ClientID) <= 256 && tokenChars.MatchString(g.ClientID) &&
		(g.Secret == "" || len(g.Secret) <= 512 && tokenChars.MatchString(g.Secret)) && (g.Access == "" || validToken(g.Access))
}

func sodaCookie(v string) string {
	v = strings.TrimSpace(v)
	if len(v) > 16384 || strings.ContainsAny(v, "\r\n") {
		return ""
	}
	req := http.Request{Header: http.Header{"Cookie": {v}}}
	var selected []string
	for _, c := range req.Cookies() {
		if slices.Contains([]string{"sessionid", "sessionid_ss", "sid_tt", "sid_guard"}, c.Name) && c.Value != "" {
			selected = append(selected, c.Name+"="+c.Value)
		}
	}
	return strings.Join(selected, "; ")
}
func validStored(s, v string) bool {
	if s == "soda" {
		return v != "" && sodaCookie(v) == v
	}
	return s == "spotify" && decodeGrant(v).valid()
}

func (a *accounts) saveManual(c *gin.Context) {
	s := c.Param("source")
	var in struct {
		Credential string `json:"credential"`
		Refresh    string `json:"refresh_token"`
		ClientID   string `json:"client_id"`
		Secret     string `json:"client_secret"`
	}
	if c.ShouldBindJSON(&in) != nil {
		fail(c, 400, "请检查登录凭据")
		return
	}
	value := sodaCookie(in.Credential)
	info := accountInfo{Source: s, State: "saved"}
	if s == "spotify" {
		g := spotifyGrant{Access: strings.TrimSpace(in.Credential), Refresh: strings.TrimSpace(in.Refresh), ClientID: strings.TrimSpace(in.ClientID), Secret: strings.TrimSpace(in.Secret)}
		// Use one source of identity: do not let an unrelated access token
		// inherit a refresh token and a previous user's sharing permission.
		if g.Access != "" && g.Refresh != "" {
			fail(c, 400, "请选择访问令牌或自动刷新方式")
			return
		}
		info.AutoRefresh = g.Refresh != ""
		value = g.encode()
	}
	if !validStored(s, value) {
		fail(c, 400, "凭据格式无效，请检查后重试")
		return
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.info[s].State == "locked" || a.store.put(s, value) != nil {
		fail(c, 503, "钥匙串写入失败，原有凭据未更改")
		return
	}
	if s == "spotify" {
		a.spotifyLogin = nil
		a.pendingSave = false
		a.spotifyIdentity++
	}
	a.manual[s] = value
	a.version[s]++
	a.info[s] = info
	success(c, info)
}

var accountClient = &http.Client{Timeout: 12 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

func probeSoda(ctx context.Context, cookie string) string {
	// Same profile endpoint and client parameters used by music-lib's
	// playlist reader. No playlist titles or profile data are retained.
	now := time.Now().UnixMilli()
	device := strconv.FormatInt(now, 10)
	q := url.Values{
		"aid": {"386088"}, "app_name": {"luna_pc"}, "region": {"cn"}, "geo_region": {"cn"}, "os_region": {"cn"},
		"device_id": {device}, "iid": {strconv.FormatInt(now+1, 10)}, "fp": {device},
		"version_name": {"3.3.0"}, "version_code": {"30030000"}, "channel": {"official"}, "build_mode": {"master"},
		"ac": {"wifi"}, "tz_name": {"Asia/Shanghai"}, "device_platform": {"windows"}, "device_type": {"Windows"}, "os_version": {"Windows 11"},
	}
	req, _ := http.NewRequestWithContext(ctx, "GET", "https://api.qishui.com/luna/pc/me?"+q.Encode(), nil)
	req.Header.Set("Cookie", cookie)
	req.Header.Set("User-Agent", "LunaPC/3.3.0(359450208)")
	req.Header.Set("x-luna-background-type", "foreground")
	req.Header.Set("x-luna-is-background-req", "0")
	req.Header.Set("x-luna-is-local-user", "1")
	res, err := accountClient.Do(req)
	if err != nil {
		return "unknown"
	}
	defer res.Body.Close()
	if res.StatusCode == 401 {
		return "expired"
	}
	var data struct {
		Code *int `json:"status_code"`
		Me   *struct {
			ID string `json:"id"`
		} `json:"my_info"`
	}
	if res.StatusCode != 200 || json.NewDecoder(io.LimitReader(res.Body, 1<<20)).Decode(&data) != nil || data.Code == nil {
		return "unknown"
	}
	if *data.Code == 1000016 {
		return "expired"
	}
	if *data.Code == 0 && data.Me != nil {
		if data.Me.ID != "" && data.Me.ID != "0" {
			return "verified"
		}
		return "expired"
	}
	return "unknown"
}

func probeSpotify(ctx context.Context, token string) string {
	req, _ := http.NewRequestWithContext(ctx, "GET", "https://api.spotify.com/v1/me/playlists?limit=1", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	res, err := accountClient.Do(req)
	if err != nil {
		return "unknown"
	}
	defer res.Body.Close()
	switch res.StatusCode {
	case 200:
		var data struct {
			Items []json.RawMessage `json:"items"`
		}
		if json.NewDecoder(io.LimitReader(res.Body, 1<<20)).Decode(&data) == nil && data.Items != nil {
			return "verified"
		}
	case 401:
		return "expired"
	case 403:
		return "denied"
	}
	return "unknown"
}

func (g *spotifyGrant) renew(ctx context.Context) string {
	form := url.Values{"grant_type": {"refresh_token"}, "refresh_token": {g.Refresh}}
	if g.Secret == "" {
		form.Set("client_id", g.ClientID)
	}
	return g.requestTokens(ctx, form)
}

func (g *spotifyGrant) requestTokens(ctx context.Context, form url.Values) string {
	req, _ := http.NewRequestWithContext(ctx, "POST", "https://accounts.spotify.com/api/token", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	if g.Secret != "" {
		req.SetBasicAuth(g.ClientID, g.Secret)
	}
	res, err := accountClient.Do(req)
	if err != nil {
		return "unknown"
	}
	defer res.Body.Close()
	var data struct {
		Access    string `json:"access_token"`
		Refresh   string `json:"refresh_token"`
		Expires   int64  `json:"expires_in"`
		Scope     string `json:"scope"`
		TokenType string `json:"token_type"`
		Error     string `json:"error"`
	}
	if json.NewDecoder(io.LimitReader(res.Body, 65536)).Decode(&data) != nil {
		return "unknown"
	}
	if data.Error == "invalid_grant" {
		return "expired"
	}
	if data.Error == "invalid_client" || data.Error == "unauthorized_client" {
		return "denied"
	}
	if res.StatusCode != 200 || !validToken(data.Access) || data.Expires < 1 || data.Expires > 31536000 {
		return "unknown"
	}
	initial := form.Get("grant_type") == "authorization_code"
	if initial && (!strings.EqualFold(data.TokenType, "Bearer") || !validToken(data.Refresh)) {
		return "unknown"
	}
	if (initial || data.Scope != "") && !slices.Contains(strings.Fields(data.Scope), spotifyScope) {
		return "denied"
	}
	if data.Refresh != "" {
		if !validToken(data.Refresh) {
			return "unknown"
		}
		g.Refresh = data.Refresh
	}
	g.Access = data.Access
	g.Expiry = time.Now().Unix() + data.Expires
	return "saved"
}

func (a *accounts) blockSpotify(version uint64, state string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.version["spotify"] != version {
		return
	}
	info := a.info["spotify"]
	info.Shared = false
	info.State = state
	a.info["spotify"] = info
	a.version["spotify"]++
}

// Serialize token rotation without blocking logout or any other platform.
// A newer manual login, revocation or logout invalidates the caller's version.
func (a *accounts) spotifyAccess(ctx context.Context, version uint64, check bool) (string, string) {
	a.spotifyMu.Lock()
	defer a.spotifyMu.Unlock()
	const s = "spotify"
	a.mu.Lock()
	raw, identity := a.manual[s], a.spotifyIdentity
	if raw == "" || version != a.version[s] || ctx.Err() != nil {
		a.mu.Unlock()
		return "", "unknown"
	}
	if a.pendingSave {
		if a.store.put(s, raw) != nil {
			a.mu.Unlock()
			return "", "unsaved"
		}
		a.pendingSave = false
	}
	a.mu.Unlock()
	g := decodeGrant(raw)
	state := "saved"
	refresh := g.Refresh != "" && (g.Access == "" || g.Expiry <= time.Now().Unix()+60)
	if !refresh && check {
		state = probeSpotify(ctx, g.Access)
		refresh = state == "expired" && g.Refresh != ""
	}
	if refresh {
		if state = g.renew(ctx); state != "saved" {
			return "", state
		}
		a.mu.Lock()
		// Retain a rotated token even if access was revoked while the request
		// was in flight. Never restore a logged-out or replaced account.
		if raw != a.manual[s] || identity != a.spotifyIdentity {
			a.mu.Unlock()
			return "", "unknown"
		}
		next := g.encode()
		a.manual[s] = next
		a.pendingSave = a.store.put(s, next) != nil
		pending, changed := a.pendingSave, version != a.version[s]
		a.mu.Unlock()
		if pending {
			return "", "unsaved"
		}
		if changed {
			return "", "unknown"
		}
		if check {
			state = probeSpotify(ctx, g.Access)
		}
	}
	if state != "verified" && state != "saved" {
		return "", state
	}
	return (spotifyGrant{Access: g.Access}).encode(), state
}
