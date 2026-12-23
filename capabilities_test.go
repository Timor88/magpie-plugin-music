package main

import (
	"encoding/json"
	"net/url"
	"strings"
	"testing"
)

func TestPlatformMatrix(t *testing.T) {
	r := routes(testHost, t.TempDir(), "auto")
	for _, tc := range []struct {
		filter string
		count  int
	}{
		{"", 13}, {"?feature=recommend", 5}, {"?feature=album_link", 11}, {"?source=qq", 1}, {"?source=apple&feature=recommend", 0},
	} {
		w := call(r, "GET", "/api/v1/platforms"+tc.filter, "", "")
		var result struct {
			Data struct {
				Features  []feature
				Platforms []platformInfo
			}
		}
		if json.Unmarshal(w.Body.Bytes(), &result) != nil || len(result.Data.Platforms) != tc.count || len(result.Data.Features) != 14 {
			t.Fatalf("unexpected matrix: %s", tc.filter)
		}
		for _, p := range result.Data.Platforms {
			if len(p.Capabilities) != 14 {
				t.Fatalf("incomplete %s", p.ID)
			}
			for _, f := range result.Data.Features {
				want := "supported"
				switch {
				case f.ID == "qr_login" && !strings.Contains(" netease qq kugou bilibili ", " "+p.ID+" "), f.ID == "user_playlists" && !strings.Contains(" netease qq kugou soda spotify ", " "+p.ID+" "), f.ID == "playlist_categories" && strings.Contains(" bilibili jamendo fivesing ", " "+p.ID+" "):
					want = "unsupported"
				case strings.HasPrefix(f.ID, "album") && (p.ID == "bilibili" || p.ID == "fivesing"):
					want = "unsupported"
				case f.ID == "recommend" && !strings.Contains(" netease qq kugou kuwo spotify ", " "+p.ID+" "):
					want = "unsupported"
				case f.ID == "download" && (p.ID == "apple" || p.ID == "spotify"):
					want = "preview"
				case f.ID == "playlist_search" && (p.ID == "jamendo" || p.ID == "qianqian"):
					want = "unstable"
				}
				if p.Capabilities[f.ID] != want {
					t.Errorf("%s/%s: want %s, got %s", p.ID, f.ID, want, p.Capabilities[f.ID])
				}
			}
		}
	}
	for _, path := range []string{"platforms?feature=invalid", "playlist/recommend?sources=apple", "music/search?type=album&sources=bilibili&q=abc", "music/resolve?q=abc", "music/resolve?type=bad&q=https://music.163.com/"} {
		if w := call(r, "GET", "/api/v1/"+path, "", ""); w.Code != 400 {
			t.Errorf("expected rejection %s: %d", path, w.Code)
		}
	}
}

func TestResolveDispatch(t *testing.T) {
	for _, tc := range []struct{ raw, source, kind string }{
		{"https://music.163.com/#/playlist?id=123", "netease", "playlist"},
		{"https://music.163.com/#/album?id=123", "netease", "album"},
		{"https://music.apple.com/cn/album/a/123?i=321", "apple", "song"},
		{"https://music.apple.com/us/album/best-playlist/123", "apple", "album"},
		{"https://5sing.kugou.com/1/dj/abc.html", "fivesing", "playlist"},
		{"https://y.qq.com/n/ryqq/songDetail/123?next=163.com", "qq", "song"},
		{"spotify:album:1234567890123456789012", "spotify", "album"},
	} {
		if shareSource(tc.raw) != tc.source || linkTypes(tc.raw, "auto")[0] != tc.kind || linkTypes(tc.raw, "playlist")[0] != "playlist" {
			t.Error(tc.raw)
		}
	}
	r := routes(testHost, t.TempDir(), "auto")
	for _, bad := range []string{"https://music.163.com.evil.example/song", "https://example.org/?url=music.163.com", "https://user@music.163.com/song", "https://y.qq.com:1234/", "http://127.0.0.1/", "spotify:album:../x"} {
		for _, path := range []string{"music/resolve", "music/search"} {
			w := call(r, "GET", "/api/v1/"+path+"?q="+url.QueryEscape(bad), "", "")
			if w.Code != 400 {
				t.Errorf("accepted %s %s", path, bad)
			}
		}
	}
}
