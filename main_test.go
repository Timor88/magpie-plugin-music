package main

import (
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

const testHost = "127.0.0.1:1201"

func call(r http.Handler, method, path, origin, key string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, "http://"+testHost+path, nil)
	req.Header.Set("Origin", origin)
	req.Header.Set("X-Music-Client", key)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	return w
}

func TestLocalAPI(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := routes(testHost, t.TempDir(), "auto")
	for _, tc := range []struct {
		path     string
		code     int
		contains string
	}{
		{"/healthz", 200, "magpie-plugin-music"},
		{"/api/v1/platforms", 200, "netease"},
		{"/api/v1/music/qualities?source=qq", 200, "qualities"},
		{"/api/v1/music/search?q=", 400, ""},
		{"/api/v1/music/search?q=https://example.org/music.163.com", 400, ""},
		{"/api/v1/music/search?q=hello&sources=invalid", 400, ""},
		{"/api/v1/music/url?source=qq&id=a&url=http://localhost", 400, ""},
		{"/api/v1/music/stream?source=qq&id=a&extra=1", 400, ""},
		{"/api/v1/music/lyric?id=1", 400, ""},
		{"/api/v1/system/cookies", 404, ""},
		{"/music/cookies", 404, ""},
		{"/api/v1/downloads", 200, "files"},
	} {
		w := call(r, "GET", tc.path, "", "")
		if w.Code != tc.code || !strings.Contains(w.Body.String(), tc.contains) {
			t.Errorf("%s: %d %s", tc.path, w.Code, w.Body)
		}
	}
	req := httptest.NewRequest("GET", "http://bad.example/api/v1/platforms", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != 403 {
		t.Fatal("unexpected Host accepted")
	}
	if call(r, "POST", "/api/v1/music/download?source=qq&id=123", "", "").Code != 403 {
		t.Fatal("missing header accepted")
	}
}

func TestOpaqueFrame(t *testing.T) {
	r := routes(testHost, t.TempDir(), "auto")
	index := call(r, "GET", "/", "null", "")
	if index.Header().Get("Access-Control-Allow-Origin") != "" {
		t.Fatal("HTML must not be readable cross-origin")
	}
	match := regexp.MustCompile(`data-client="([A-Z2-7]+)"`).FindStringSubmatch(index.Body.String())
	if len(match) != 2 {
		t.Fatal("missing nonce")
	}
	p := "/api/v1/platforms"
	if call(r, "GET", p, "null", "local").Code != 403 || call(r, "GET", p, "https://other.example", match[1]).Code != 403 {
		t.Fatal("untrusted origin accepted")
	}
	if call(r, "OPTIONS", p, "null", "").Code != 204 {
		t.Fatal("preflight")
	}
	w := call(r, "GET", p, "null", match[1])
	if w.Code != 200 || w.Header().Get("Access-Control-Allow-Origin") != "null" {
		t.Fatal("sandbox page cannot reach its API")
	}
}

type interrupted struct{}

func (interrupted) Read([]byte) (int, error) { return 0, errors.New("cancelled") }

func TestDownloads(t *testing.T) {
	dir := t.TempDir()
	for _, data := range []string{"first", "second"} {
		path, err := writeTrack(dir, "../../不可覆盖", ".mp3", strings.NewReader(data))
		if err != nil || filepath.Dir(path) != dir {
			t.Fatal(path, err)
		}
		if got, err := os.ReadFile(path); err != nil || string(got) != data {
			t.Fatal("wrong file")
		}
	}
	if _, err := writeTrack(dir, "bad", ".exe", strings.NewReader("x")); err == nil {
		t.Fatal("unrecognized extension")
	}
	if _, err := writeTrack(dir, "cancelled", ".mp3", io.MultiReader(strings.NewReader("partial"), interrupted{})); err == nil {
		t.Fatal("expected error")
	}
	files, err := os.ReadDir(dir)
	if err != nil || len(files) != 2 {
		t.Fatal("file overwritten or temporary file left", files, err)
	}
}
