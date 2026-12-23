package main

import (
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"

	"github.com/guohuiyuan/go-music-api/service"
	"github.com/guohuiyuan/music-lib/model"
)

type fakeLibrary struct {
	personalProvider
	credential string
	before     func()
}

func (f fakeLibrary) GetUserPlaylists(page, limit int) ([]model.Playlist, error) {
	if f.credential == "" {
		panic("missing account")
	}
	if f.before != nil {
		f.before()
	}
	return []model.Playlist{{ID: "profile:favorites", Name: "我的歌单", Description: "secret", Extra: map[string]string{"test": "secret"}, Link: "secret", Creator: "secret", Cover: "secret"}}, nil
}
func (f fakeLibrary) GetPlaylistSongs(id string) ([]model.Song, error) {
	name := "public"
	if f.credential != "" {
		name = "private"
	}
	return []model.Song{{ID: id, Name: name, Extra: map[string]string{"cookie": "secret"}, URL: "secret"}}, nil
}
func TestPlaylistPrivacy(t *testing.T) {
	v := &testVault{values: map[string]string{"qq": "qm_keyst=secret"}}
	a := newAccounts(v)
	t.Cleanup(func() { service.CM.SetAll(map[string]string{"qq": ""}) })
	a.mcpKey = "plugin"
	var before func()
	a.provider = func(s, credential string) personalProvider {
		return fakeLibrary{credential: credential, before: before}
	}
	r := configuredRoutes(testHost, t.TempDir(), "auto", a)
	key := regexp.MustCompile(`data-client="([A-Z2-7]+)"`).FindStringSubmatch(call(r, "GET", "/", "", "").Body.String())[1]
	request := func(route, client, body string, want int, contains string) {
		t.Helper()
		method := "GET"
		if body != "" {
			method = "POST"
		}
		req := httptest.NewRequest(method, "http://"+testHost+"/api/v1/"+route, strings.NewReader(body))
		if client == "plugin" {
			req.Header.Set("X-Music-Plugin", client)
			client = "local"
		}
		req.Header.Set("X-Music-Client", client)
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		if w.Code != want || strings.Contains(w.Body.String(), "secret") || !strings.Contains(w.Body.String(), contains) {
			t.Errorf("%s: unexpected response status %d, expected %d and %q", route, w.Code, want, contains)
		}
	}
	const user = "playlist/user?source=qq"
	const detail = "playlist/detail?source=qq&id="
	const grant = "accounts/qq/share"
	const yes = `{"enabled":true}`
	const no = `{"enabled":false}`
	request(user, key, "", 200, "我的歌单")
	request(user, "plugin", "", 403, "未授权")
	request(detail+"profile:favorites", "plugin", "", 403, "")
	request(detail+"123", "plugin", "", 200, "public")
	request(grant, "plugin", yes, 403, "")
	request(grant, key, yes, 200, "true")
	request(user, "local", "", 403, "")
	request(user, "plugin", "", 200, "我的歌单")
	request(detail+"profile:favorites", "plugin", "", 200, "private")
	request("playlist/user?source=netease", "plugin", "", 403, "")
	request("playlist/user?source=netease", key, "", 401, "")
	request("playlist/user?source=bilibili", key, "", 400, "")
	request(user+"&page=0", key, "", 400, "")
	request(user+"&limit=51", key, "", 400, "")
	before = func() { request(grant, key, no, 200, "false") }
	request(user, "plugin", "", 403, "变更")
	before = nil
	request(user, "plugin", "", 403, "")
	request(grant, key, yes, 200, "")
	request("accounts/qq/logout", key, "{}", 200, "false")
	request(user, "plugin", "", 403, "")
	const session = "accounts/spotify/manual"
	const token = `{"credential":"secret-temporary-token"}`
	request(session, "plugin", token, 403, "")
	request(session, key, token, 200, "saved")
	request("playlist/user?source=spotify", "plugin", "", 403, "")
	request("accounts/spotify/share", key, yes, 200, "")
	request("playlist/user?source=spotify", "plugin", "", 200, "我的歌单")
	request(session, key, token, 200, "false")
	request("accounts/spotify/logout", key, "{}", 200, "off")
	if v.values["spotify"] != "" || a.credential("spotify") != "" || service.CM.Get("spotify") != "" {
		t.Fatal("session credential persisted")
	}
	if sodaCookie("sessionid=safe; unrelated=discard") != "sessionid=safe" || validToken("https://example.com") {
		t.Fatal("invalid credential handling")
	}
	for _, route := range []string{"playlist/categories?source=jamendo", "playlist/category?source=qq", "playlist/category?source=qq&category=1&page=1001", "playlist/category?source=qq&category=https://example.com"} {
		request(route, key, "", 400, "")
	}
}
