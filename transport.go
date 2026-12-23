package main

import (
	"net/http"
	"strings"

	"github.com/guohuiyuan/go-music-api/handler"
)

// The pinned library uses http.DefaultTransport for both platform requests
// and streams. Enforce the boundary on every hop, including redirects.
type accountTransport struct{ base http.RoundTripper }

func accountHost(host string) string {
	switch host {
	case "api.qishui.com":
		return "soda"
	case "music.163.com", "interface.music.163.com", "interface3.music.163.com":
		return "netease"
	case "api.bilibili.com", "passport.bilibili.com", "www.bilibili.com":
		return "bilibili"
	case "y.qq.com", "c.y.qq.com", "i.y.qq.com", "u.y.qq.com", "szu.y.qq.com", "shu.y.qq.com", "s.plcloud.music.qq.com",
		"graph.qq.com", "xui.ptlogin2.qq.com", "ssl.ptlogin2.qq.com", "open.weixin.qq.com", "lp.open.weixin.qq.com":
		return "qq"
	case "vip.kugou.com", "www.kugou.com", "wwwapi.kugou.com", "gateway.kugou.com", "login-user.kugou.com", "userservice.kugou.com", "m.kugou.com", "mobilecdn.kugou.com", "mobilecdnbj.kugou.com", "songsearch.kugou.com", "lyrics.kugou.com", "krcs.kugou.com", "tracker.kugou.com", "trackercdn.kugou.com", "trackercdnbj.kugou.com":
		return "kugou"
	}
	return ""
}

func (t accountTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	host := strings.ToLower(r.URL.Hostname())
	provider := accountHost(host)
	// go-music-api copies the full account cookie into the media request.
	// Media servers only need the signed URL and normal playback headers.
	first := r
	for first.Response != nil && first.Response.Request != nil {
		first = first.Response.Request
	}
	media := first.Method == "GET" && first.UserAgent() == handler.UA_Common &&
		(first.Referer() == handler.Ref_Netease || first.Referer() == "http://y.qq.com" || first.Referer() == handler.Ref_Bilibili || (first.Referer() == "" && accountHost(strings.ToLower(first.URL.Hostname())) == ""))
	upgrade := r.URL.Scheme == "http" && provider != "" && r.URL.Port() == "" &&
		(provider == "netease" || r.Header.Get("Cookie") != "")
	if upgrade || r.Header.Get("Cookie") != "" {
		r = r.Clone(r.Context())
		if upgrade {
			r.URL.Scheme = "https"
		}
		trusted := provider != "" && r.URL.Scheme == "https" && (r.URL.Port() == "" || r.URL.Port() == "443") &&
			(r.Host == "" || strings.EqualFold(r.Host, r.URL.Host)) && r.URL.User == nil
		crossProvider := first != r && accountHost(strings.ToLower(first.URL.Hostname())) != provider
		if media || !trusted || crossProvider || (provider != "netease" && isNeteaseCookie(r)) {
			r.Header.Del("Cookie")
		}
	}
	resp, err := t.base.RoundTrip(r)
	if err == nil && media {
		resp.Header.Del("Set-Cookie")
		resp.Header.Del("Set-Cookie2")
	}
	return resp, err
}

func isNeteaseCookie(r *http.Request) bool {
	for _, c := range r.Cookies() {
		switch strings.ToUpper(c.Name) {
		case "MUSIC_U", "MUSIC_A", "MUSIC_R_T", "__CSRF", "NMTID":
			return true
		}
	}
	return false
}
