package main

import (
	"encoding/json"
	"errors"
	"net"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func TestMusicSettings(t *testing.T) {
	dir := t.TempDir()
	p := newSettings(testHost, dir, "auto")
	r := musicRoutes(testHost, p, nil)
	const path = "/api/v1/settings"
	key := regexp.MustCompile(`data-client="([A-Z2-7]+)"`).FindStringSubmatch(call(r, "GET", "/", "", "").Body.String())[1]
	for _, auth := range []string{"", "local", "stale"} {
		for _, method := range []string{"GET", "POST"} {
			if call(r, method, path, "", auth).Code != 403 {
				t.Fatal("settings accessible without a page token")
			}
		}
	}
	if call(r, "GET", path, "http://127.0.0.1:1202", key).Code != 403 {
		t.Fatal("cross-port settings leak")
	}
	if w := call(r, "GET", "/healthz", "http://127.0.0.1:1202", ""); w.Header().Get("Access-Control-Allow-Origin") != "http://127.0.0.1:1202" {
		t.Fatal("cannot reconnect")
	}
	if w := call(r, "GET", path, "null", key); w.Code != 200 || !strings.Contains(w.Body.String(), `"editable":false`) {
		t.Fatal("missing standalone status")
	}
	post := func(body string, want int) {
		t.Helper()
		req := httptest.NewRequest("POST", "http://"+testHost+path, strings.NewReader(body))
		req.Header.Set("Origin", "null")
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Music-Client", key)
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		if w.Code != want || strings.Contains(w.Body.String(), "private-error") {
			t.Fatalf("unexpected response %d %s", w.Code, w.Body)
		}
	}
	post("{}", 409)
	var saved musicOptions
	p.save = func(next musicOptions) error { saved = next; return nil }
	for _, invalid := range []string{
		`{"port":1201,"quality":"auto","downloadDir":"relative"}`,
		`{"port":1201,"quality":"auto","downloadDir":"/"}`,
		`{"port":1201,"quality":"bogus"}`,
		`{"port":1201,"quality":"high","plugin":"other"}`,
		`{"port":1201,"quality":"high"}{}`,
		`{"port":65536,"quality":"high"}`,
		`{"port":6000,"quality":"high"}`,
	} {
		post(invalid, 400)
	}
	asJSON := func(o musicOptions) string { b, _ := json.Marshal(o); return string(b) }
	post(asJSON(p.current), 200)
	if saved.Port != 0 {
		t.Fatal("unexpected save")
	}
	file := filepath.Join(dir, "regular-file")
	if err := os.WriteFile(file, []byte("untouched"), 0600); err != nil {
		t.Fatal(err)
	}
	post(asJSON(musicOptions{file, "high", 1201}), 400)
	p.save = func(musicOptions) error { return errors.New("private-error") }
	next := musicOptions{filepath.Join(dir, "目录 测试"), "high", 1201}
	post(asJSON(next), 503)
	p.save = func(next musicOptions) error { saved = next; return nil }
	post(asJSON(next), 200)
	if next != saved {
		t.Fatal("wrong options")
	}
	if files, err := os.ReadDir(next.DownloadDir); err != nil || len(files) > 0 {
		t.Fatal("directory probe failed to clean up")
	}
	post(asJSON(next), 409)
}
func TestSettingsValidation(t *testing.T) {
	sock, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Skip("loopback unavailable")
	}
	defer sock.Close()
	p := newSettings(testHost, t.TempDir(), "auto")
	change := musicOptions{"~/Music/测试", "preview", sock.Addr().(*net.TCPAddr).Port}
	if p.validate(&change) == nil {
		t.Fatal("busy port accepted")
	}
	change.Port = 1201
	if p.validate(&change) != nil || !filepath.IsAbs(change.DownloadDir) {
		t.Fatal("home path not expanded")
	}
	change.DownloadDir = ""
	if p.validate(&change) != nil || change.DownloadDir != p.defaultDir {
		t.Fatal("default download directory")
	}
}
func TestMergeOptions(t *testing.T) {
	next := musicOptions{"/test folder", "lossless", 1234}
	result, err := mergeOptions([]byte("No options set. Its package suggests:\n"+`{"extra":{"n":1},"quality":"auto"}`), next)
	if err != nil || !strings.Contains(string(result), `"extra":{"n":1}`) {
		t.Fatal("lost extra options")
	}
	var got musicOptions
	if json.Unmarshal(result, &got) != nil || got != next {
		t.Fatal("wrong merged options")
	}
	if _, err := mergeOptions([]byte("unexpected"), next); err == nil {
		t.Fatal("unsafe overwrite")
	}
}
