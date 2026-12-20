package main

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/guohuiyuan/music-lib/model"
)

func TestLXLocalBridge(t *testing.T) {
	file := filepath.Join(t.TempDir(), "lx.json")
	b := newLX(file)
	r := gin.New()
	b.register(r, "http://"+testHost, "page")
	request := func(method, path, body string, auth bool) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, "http://"+testHost+path, strings.NewReader(body))
		if auth {
			req.Header.Set("X-Music-LX", "1")
			req.Header.Set("X-Music-Client", "page")
		}
		if strings.Contains(path, "/stream/") {
			req.Header.Set("Origin", "null")
			req.Header.Set("Range", "bytes=99-102")
		}
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		return w
	}
	b.resolve = func(q url.Values, fallback bool, cookie string) (string, string, error) {
		return "https://ws.stream.qqmusic.qq.com/test.mp3?private=1", "128k", nil
	}
	b.client.Transport = searchTransport(func(req *http.Request) (*http.Response, error) {
		if req.Header.Get("Cookie") != "" || req.Header.Get("Range") != "bytes=99-102" {
			t.Fatal("unexpected media headers")
		}
		return &http.Response{StatusCode: 206, Header: http.Header{"Content-Range": {"bytes 99-102/1000"}, "Content-Type": {"audio/mpeg"}, "Set-Cookie": {"private=2"}}, Body: io.NopCloser(strings.NewReader("test"))}, nil
	})
	const query = "/lx/v1/url?source=tx&id=abc123&type=128k"
	if request("GET", query, "", false).Code != 403 || request("GET", query+"&url=http://127.0.0.1", "", true).Code != 400 || request("POST", "/api/v1/lx", "{}", false).Code != 403 {
		t.Fatal("missing request guard")
	}
	issue := func() string {
		res := request("GET", query, "", true)
		var data struct{ Data struct{ URL string } }
		if json.Unmarshal(res.Body.Bytes(), &data) != nil || strings.Contains(res.Body.String(), "private") || data.Data.URL == "" {
			t.Fatal("unsafe URL response")
		}
		return strings.TrimPrefix(data.Data.URL, "http://"+testHost)
	}
	path := issue()
	for _, method := range []string{"GET", "HEAD"} {
		res := request(method, path, "", false)
		if res.Code != 206 || res.Header().Get("Set-Cookie") != "" || res.Header().Get("Content-Range") != "bytes 99-102/1000" || (method == "GET") != (res.Body.String() == "test") {
			t.Fatal("stream mismatch")
		}
	}
	for key, ticket := range b.tickets {
		ticket.expiry = time.Now().Add(-time.Minute)
		b.tickets[key] = ticket
	}
	if request("GET", path, "", false).Code != 410 {
		t.Fatal("expired ticket accepted")
	}
	path = issue()
	if request("POST", "/api/v1/lx", `{"sources":["wy"],"fallback":false}`, true).Code != 200 || request("GET", path, "", false).Code != 410 || request("GET", query, "", true).Code != 403 {
		t.Fatal("disabled sources still playing")
	}
	if opt := newLX(file).options; opt.Fallback || !slices.Equal(opt.Sources, []string{"wy"}) {
		t.Fatal("options not restored")
	}
	js := request("GET", "/lx/music.js", "", false).Body.String()
	if !strings.Contains(js, `"wy"`) || strings.Contains(js, `"tx"`) || strings.Contains(js, "__LX_") {
		t.Fatal("source export")
	}
}

type lxTestProvider struct{ calls []string }

func (p *lxTestProvider) GetDownloadURLWithQuality(song *model.Song, level string) (string, error) {
	p.calls = append(p.calls, level)
	if level == "standard" {
		return "audio", nil
	}
	return "", errors.New("unavailable")
}
func TestLXFallback(t *testing.T) {
	q := url.Values{"type": {"flac"}}
	p := &lxTestProvider{}
	if _, _, err := lxTryLevels(p, model.Song{}, q, false); err == nil || len(p.calls) != 1 {
		t.Fatal("strict quality")
	}
	p.calls = nil
	if _, level, err := lxTryLevels(p, model.Song{}, q, true); err != nil || level != "128k" || !slices.Equal(p.calls, []string{"lossless", "high", "standard"}) {
		t.Fatal("fallback order")
	}
	for _, bad := range []string{"https://127.0.0.1/x", "https://music.126.net.evil.test/", "https://evil.test@music.126.net", "file:///tmp/x"} {
		u, _ := url.Parse(bad)
		if lxMediaHost(u) {
			t.Fatal(bad)
		}
	}
}
