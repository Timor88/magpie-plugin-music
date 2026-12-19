package main

import (
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/guohuiyuan/go-music-api/handler"
	"github.com/guohuiyuan/music-lib/model"
	"github.com/guohuiyuan/music-lib/netease"
)

func TestNeteaseFallback(t *testing.T) {
	old := http.DefaultTransport
	t.Cleanup(func() { http.DefaultTransport = old })
	seen := false
	http.DefaultTransport = accountTransport{searchTransport(func(r *http.Request) (*http.Response, error) {
		if r.URL.Scheme != "https" {
			t.Error("insecure request")
		}
		if r.URL.Path == "/weapi/song/enhance/player/url" {
			seen = true
			if r.URL.Host != "music.163.com" || !strings.Contains(r.Header.Get("Cookie"), "MUSIC_U=fixture") {
				t.Error("unexpected fallback")
			}
		}
		return &http.Response{StatusCode: 200, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(`{"code":200,"data":[]}`)), Request: r}, nil
	})}
	_, _ = netease.New("MUSIC_U=fixture").GetDownloadURL(&model.Song{ID: "123", Source: "netease"})
	if !seen {
		t.Fatal("did not exercise fallback")
	}
}

func TestCookieIsolation(t *testing.T) {
	for _, tc := range []struct {
		url, cookie, ref string
		keep             bool
	}{
		{"https://music.163.com/", "MUSIC_U=x", "", true},
		{"https://music.163.com/", "MUSIC_U=x", handler.Ref_Netease, false},
		{"http://music.163.com:80/", "MUSIC_U=x", "", false},
		{"https://music.163.com:444/", "MUSIC_U=x", "", false},
		{"https://music.163.com.example.org/", "MUSIC_U=x", "", false},
		{"https://m701.music.126.net/test", "MUSIC_U=x", handler.Ref_Netease, false},
		{"https://u.y.qq.com/", "MUSIC_U=x", "", false},
		{"https://vip.kugou.com/", "token=x; userid=1", "", true},
	} {
		req, _ := http.NewRequest("GET", tc.url, nil)
		req.Header.Set("User-Agent", handler.UA_Common)
		req.Header.Set("Referer", tc.ref)
		req.Header.Set("Cookie", tc.cookie)
		tr := accountTransport{searchTransport(func(r *http.Request) (*http.Response, error) {
			if (r.Header.Get("Cookie") != "") != tc.keep {
				t.Errorf("cookie boundary %s %s", tc.url, tc.ref)
			}
			return &http.Response{StatusCode: 200, Header: http.Header{"Set-Cookie": {"test=x"}}}, nil
		})}
		resp, _ := tr.RoundTrip(req)
		if tc.ref != "" && resp.Header.Get("Set-Cookie") != "" {
			t.Error("reflected media cookie")
		}
		if req.Header.Get("Cookie") != tc.cookie {
			t.Error("mutated original request")
		}
	}
}

func TestProfileLookup(t *testing.T) {
	old := http.DefaultTransport
	t.Cleanup(func() { http.DefaultTransport = old })
	for _, tc := range []struct {
		source, body, state string
		member              int
	}{
		{"netease", `{"code":200,"profile":{"userId":7,"vipType":11}}`, "verified", 1},
		{"netease", `{"code":200,"profile":{"userId":7,"vipType":0}}`, "verified", 0},
		{"netease", `{"code":301}`, "expired", -1},
		{"netease", `{"code":500}`, "unknown", -1},
		{"bilibili", `{"code":0,"data":{"isLogin":true,"vipType":1,"vipStatus":1}}`, "verified", 1},
		{"bilibili", `{"code":-101}`, "expired", -1},
	} {
		calls := 0
		http.DefaultTransport = accountTransport{searchTransport(func(r *http.Request) (*http.Response, error) {
			calls++
			if r.URL.Scheme != "https" || accountHost(r.URL.Hostname()) != tc.source || r.Header.Get("Cookie") != "test=example" {
				t.Fatal("bad profile request")
			}
			return &http.Response{StatusCode: 200, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(tc.body)), Request: r}, nil
		})}
		got := probeAccount(t.Context(), tc.source, "test=example")
		if calls != 1 || got.State != tc.state || (got.VIP == nil) != (tc.member < 0) || (got.VIP != nil && *got.VIP != (tc.member == 1)) {
			t.Errorf("unexpected profile for %s", tc.body)
		}
	}
}

func TestRedirectCannotReattachMediaCookie(t *testing.T) {
	calls := 0
	tr := accountTransport{searchTransport(func(r *http.Request) (*http.Response, error) {
		calls++
		if r.Header.Get("Cookie") != "" {
			t.Fatal("media cookie reached transport")
		}
		resp := &http.Response{StatusCode: 200, Header: make(http.Header), Body: http.NoBody, Request: r}
		if calls == 1 {
			resp.StatusCode = 302
			resp.Header.Set("Location", "https://interface.music.163.com/audio")
		}
		return resp, nil
	})}
	client := http.Client{Transport: tr}
	req, _ := http.NewRequest("GET", "https://music.163.com/audio", nil)
	req.Header.Set("Cookie", "MUSIC_U=example")
	req.Header.Set("User-Agent", handler.UA_Common)
	req.Header.Set("Referer", handler.Ref_Netease)
	resp, err := client.Do(req)
	if err != nil || calls != 2 {
		t.Fatal("redirect not exercised", err)
	}
	resp.Body.Close()
}
