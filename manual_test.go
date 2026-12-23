package main

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/guohuiyuan/go-music-api/service"
)

func manualRoutes(t *testing.T, a *accounts) func(string, string, int) string {
	t.Helper()
	r := configuredRoutes(testHost, t.TempDir(), "auto", a)
	key := regexp.MustCompile(`data-client="([A-Z2-7]+)"`).FindStringSubmatch(call(r, "GET", "/", "", "").Body.String())[1]
	return func(path, body string, want int) string {
		t.Helper()
		method := "POST"
		if body == "" {
			method = "GET"
		}
		req := httptest.NewRequest(method, "http://"+testHost+"/api/v1/"+path, strings.NewReader(body))
		req.Header.Set("X-Music-Client", key)
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		if w.Code != want || strings.Contains(w.Body.String(), "fixture") || strings.Contains(w.Body.String(), "secret") {
			t.Fatalf("%s: status %d, want %d, or sensitive response", path, w.Code, want)
		}
		return w.Body.String()
	}
}
func manualTransport(t *testing.T, fn searchTransport) {
	old := http.DefaultTransport
	t.Cleanup(func() { http.DefaultTransport = old })
	http.DefaultTransport = accountTransport{fn}
}
func reply(status int, body string) *http.Response {
	return &http.Response{StatusCode: status, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(body))}
}

func TestManualAccounts(t *testing.T) {
	v := &testVault{values: map[string]string{}}
	a := newAccounts(v)
	request := manualRoutes(t, a)
	const soda = "accounts/soda/manual"
	const spot = "accounts/spotify/manual"
	request(soda, `{"credential":"sessionid=fixture-cookie; ignored=other"}`, 200)
	request(spot, `{"credential":"fixture-spotify-token"}`, 200)
	request(spot, `{"credential":"fixture-spotify-token","refresh_token":"fixture-first-refresh","client_id":"client"}`, 400)
	request(spot, `{"refresh_token":"fixture-first-refresh"}`, 400)
	request(soda, `{"credential":"unrelated=none"}`, 400)
	request("accounts/qq/manual", "{}", 404)
	request("accounts/soda/start", "{}", 404)
	request("accounts/spotify/share", `{"enabled":true}`, 200)
	a = newAccounts(v)
	request = manualRoutes(t, a)
	if a.info["spotify"].Shared || a.credential("soda") != "sessionid=fixture-cookie" || decodeGrant(a.credential("spotify")).Access != "fixture-spotify-token" || service.CM.Get("soda") != "" || service.CM.Get("spotify") != "" {
		t.Fatal("incorrectly restored session or permission")
	}
	v.reject = true
	request(spot, `{"credential":"fixture-other-token"}`, 503)
	request("accounts/soda/logout", "{}", 503)
	if a.credential("soda") == "" || decodeGrant(a.credential("spotify")).Access != "fixture-spotify-token" {
		t.Fatal("failed keychain writes changed active credentials")
	}
	v.reject = false
	status := 200
	manualTransport(t, func(r *http.Request) (*http.Response, error) {
		if r.URL.Scheme != "https" {
			t.Fatal("insecure account check")
		}
		if r.URL.Host == "api.qishui.com" && r.URL.Path == "/luna/pc/me" && r.Header.Get("Cookie") == "sessionid=fixture-cookie" {
			if status == 401 {
				return reply(200, `{"status_code":1000016}`), nil
			}
			return reply(status, `{"status_code":0,"my_info":{"id":"fixture-user"}}`), nil
		}
		if r.URL.Host == "api.spotify.com" && r.URL.Path == "/v1/me/playlists" && r.Header.Get("Authorization") == "Bearer fixture-spotify-token" {
			return reply(status, `{"items":[]}`), nil
		}
		t.Fatal("unexpected request")
		return nil, nil
	})
	for _, s := range manualSources {
		path := "accounts/" + s + "/"
		request(path+"share", `{"enabled":true}`, 200)
		for _, tc := range []struct {
			code  int
			state string
		}{{200, "verified"}, {503, "unknown"}, {401, "expired"}} {
			status = tc.code
			if !strings.Contains(request(path+"check", "{}", 200), tc.state) {
				t.Error("wrong check state", s, tc.state)
			}
		}
		if a.info[s].Shared {
			t.Error("expired account still shared")
		}
		request(path+"logout", "{}", 200)
	}
	a = newAccounts(v)
	if a.credential("soda") != "" || a.credential("spotify") != "" {
		t.Error("logout did not persist")
	}
}

func TestSpotifyRotation(t *testing.T) {
	v := &testVault{values: map[string]string{}}
	a := newAccounts(v)
	request := manualRoutes(t, a)
	const route = "accounts/spotify/manual"
	request(route, `{"refresh_token":"fixture-refresh-original","client_id":"client"}`, 200)
	var calls atomic.Int32
	manualTransport(t, func(r *http.Request) (*http.Response, error) {
		if r.URL.Host == "api.spotify.com" {
			if r.Header.Get("Authorization") == "Bearer fixture-access-first" {
				return reply(401, "{}"), nil
			}
			return reply(200, `{"items":[]}`), nil
		}
		if r.URL.String() != "https://accounts.spotify.com/api/token" || r.Method != "POST" || r.ParseForm() != nil || r.Form.Get("grant_type") != "refresh_token" {
			t.Error("wrong refresh request")
		}
		n := calls.Add(1)
		if n < 3 && (r.Form.Get("client_id") != "client" || r.Header.Get("Authorization") != "") {
			t.Error("invalid PKCE request")
		}
		if n == 1 {
			if r.Form.Get("refresh_token") != "fixture-refresh-original" {
				t.Error("wrong token")
			}
			return reply(200, `{"access_token":"fixture-access-first","refresh_token":"fixture-refresh-rotated","expires_in":3600}`), nil
		}
		if n == 2 && r.Form.Get("refresh_token") != "fixture-refresh-rotated" {
			t.Error("rotation lost")
		}
		if n == 3 {
			id, secret, ok := r.BasicAuth()
			if !ok || id != "client" || secret != "fixture-secret" || r.Form.Has("client_id") {
				t.Error("missing client authentication")
			}
		}
		return reply(200, `{"access_token":"fixture-access-second","expires_in":3600}`), nil
	})
	version := a.version["spotify"]
	var wg sync.WaitGroup
	for i := 0; i < 6; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			access, state := a.spotifyAccess(context.Background(), version, false)
			if state != "saved" || !strings.Contains(access, "fixture-access-first") || strings.Contains(access, "refresh") {
				t.Error("invalid access grant")
			}
		}()
	}
	wg.Wait()
	if calls.Load() != 1 {
		t.Fatal("duplicate token refresh")
	}
	a = newAccounts(v)
	request = manualRoutes(t, a)
	if !strings.Contains(request("accounts/spotify/check", "{}", 200), "verified") || calls.Load() != 2 || decodeGrant(v.values["spotify"]).Refresh != "fixture-refresh-rotated" {
		t.Fatal("401 recovery failed")
	}
	request(route, `{"refresh_token":"fixture-refresh-original","client_id":"client","client_secret":"fixture-secret"}`, 200)
	v.reject = true
	if !strings.Contains(request("accounts/spotify/check", "{}", 200), "unsaved") {
		t.Fatal("write failure ignored")
	}
	v.reject = false
	if !strings.Contains(request("accounts/spotify/check", "{}", 200), "verified") || calls.Load() != 3 || decodeGrant(v.values["spotify"]).Access != "fixture-access-second" {
		t.Fatal("did not retry pending write")
	}
}
func TestSpotifyLogoutDuringRefresh(t *testing.T) {
	v := &testVault{values: map[string]string{"spotify": (spotifyGrant{Access: "fixture-old-access", Refresh: "fixture-refresh-original", ClientID: "client", Expiry: time.Now().Unix() + 5}).encode()}}
	a := newAccounts(v)
	request := manualRoutes(t, a)
	started, finish := make(chan struct{}), make(chan struct{})
	manualTransport(t, func(r *http.Request) (*http.Response, error) {
		close(started)
		<-finish
		return reply(200, `{"access_token":"fixture-access-first","expires_in":3600}`), nil
	})
	done := make(chan string)
	go func() { access, _ := a.spotifyAccess(context.Background(), 0, false); done <- access }()
	<-started
	request("accounts/spotify/logout", "{}", 200)
	close(finish)
	if <-done != "" || v.values["spotify"] != "" || a.credential("spotify") != "" {
		t.Fatal("logout undone by delayed refresh")
	}
}
