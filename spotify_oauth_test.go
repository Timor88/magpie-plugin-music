package main

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"regexp"
	"strings"
	"testing"
	"time"
)

const testSpotifyID = "0123456789abcdef0123456789abcdef"
const oauthRoot = "/api/v1/accounts/spotify/oauth"
const tokenReply = `{"access_token":"fixture-test-access","refresh_token":"fixture-test-refresh","scope":"playlist-read-private","token_type":"Bearer","expires_in":30}`

func TestSpotifyBrowserFlow(t *testing.T) {
	t.Chdir(t.TempDir())
	v := &testVault{values: map[string]string{}}
	a := newAccounts(v)
	var launch string
	a.openOAuth = func(link string) error { launch = link; return nil }
	r := configuredRoutes(testHost, t.TempDir(), "auto", a)
	key := regexp.MustCompile(`data-client="([A-Z2-7]+)"`).FindStringSubmatch(call(r, "GET", "/", "", "").Body.String())[1]
	api := func(path, body string, want int) map[string]any {
		t.Helper()
		method := "POST"
		if body == "" {
			method = "GET"
		}
		req := httptest.NewRequest(method, "http://"+testHost+path, strings.NewReader(body))
		req.Header.Set("X-Music-Client", key)
		req.Header.Set("Origin", "null")
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		if w.Code != want || strings.Contains(w.Body.String(), "fixture") || strings.Contains(w.Body.String(), "verifier") {
			t.Fatalf("%s: status %d, want %d, or sensitive response", path, w.Code, want)
		}
		var res struct{ Data map[string]any }
		if json.Unmarshal(w.Body.Bytes(), &res) != nil {
			t.Fatal("invalid JSON")
		}
		return res.Data
	}
	if call(r, "POST", oauthRoot+"/start", "", "local").Code != 403 || call(r, "GET", oauthRoot, "", "local").Code != 403 {
		t.Fatal("public marker accepted")
	}
	if api(oauthRoot, "", 200)["redirect_uri"] != "http://"+testHost+spotifyCallback {
		t.Fatal("callback")
	}
	api(oauthRoot+"/start", `{"client_id":"bad"}`, 400)
	var handle string
	var auth url.Values
	start := func() {
		data := api(oauthRoot+"/start", `{"client_id":"`+testSpotifyID+`"}`, 200)
		handle = `{"id":"` + data["id"].(string) + `"}`
		if len(data) != 2 || !strings.HasPrefix(launch, "http://"+testHost+"/oauth/spotify/launch/") {
			t.Fatal("unexpected launch")
		}
		page := strings.TrimPrefix(launch, "http://"+testHost)
		w := call(r, "GET", page, "", "")
		target, err := url.Parse(w.Header().Get("Location"))
		if err != nil || target.Host != "accounts.spotify.com" || target.Scheme != "https" || target.Path != "/authorize" || w.Code != 303 {
			t.Fatal("authorize redirect")
		}
		auth = target.Query()
		if auth.Get("client_id") != testSpotifyID || auth.Get("scope") != spotifyScope || auth.Get("code_challenge_method") != "S256" || len(auth.Get("code_challenge")) != 43 || auth.Get("state") == "" || auth.Has("code_verifier") {
			t.Fatal("invalid PKCE request")
		}
		if call(r, "GET", page, "", "").Header().Get("Location") != "/oauth/spotify/result/invalid" {
			t.Fatal("reused launch URL")
		}
	}
	callback := func(query, want string) {
		t.Helper()
		w := call(r, "GET", spotifyCallback+"?"+query, "", "")
		if w.Code != 303 || w.Header().Get("Location") != "/oauth/spotify/result/"+want || strings.Contains(w.Body.String(), "fixture") || w.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("callback expected %s, got %d %s", want, w.Code, w.Header().Get("Location"))
		}
	}
	query := func() string { return "state=" + auth.Get("state") + "&code=fixture-browser-code" }
	start()
	callback("state=random&code=fixture-browser-code", "invalid")
	callback(query()+"&state=dup", "invalid")
	if api(oauthRoot+"/poll", handle, 200)["status"] != "waiting" {
		t.Fatal("state mismatch consumed login")
	}
	callback("error=access_denied&state="+auth.Get("state"), "cancelled")
	callback(query(), "invalid")
	start()
	a.spotifyLogin.expires = time.Now().Add(-time.Second)
	callback(query(), "invalid")
	if api(oauthRoot+"/poll", handle, 200)["status"] != "expired" {
		t.Fatal("expired")
	}
	start()
	oldQuery := query()
	start()
	callback(oldQuery, "invalid")
	api(oauthRoot+"/cancel", handle, 200)
	callback(query(), "invalid")
	api("/api/v1/accounts/spotify/manual", `{"credential":"fixture-prior-access"}`, 200)
	api("/api/v1/accounts/spotify/share", `{"enabled":true}`, 200)
	var revoke, wrongScope bool
	calls := 0
	manualTransport(t, func(req *http.Request) (*http.Response, error) {
		calls++
		if req.URL.String() != "https://accounts.spotify.com/api/token" || req.Method != "POST" || req.ParseForm() != nil || req.Header.Get("Authorization") != "" || req.Form.Has("client_secret") || req.Form.Get("client_id") != testSpotifyID {
			t.Fatal("token request")
		}
		if req.Form.Get("grant_type") == "refresh_token" {
			if req.Form.Get("refresh_token") != "fixture-test-refresh" {
				t.Fatal("old grant")
			}
			return reply(200, `{"access_token":"fixture-updated-access","refresh_token":"fixture-rotated-refresh","expires_in":3600}`), nil
		}
		verifier := req.Form.Get("code_verifier")
		digest := sha256.Sum256([]byte(verifier))
		if len(verifier) < 43 || base64.RawURLEncoding.EncodeToString(digest[:]) != auth.Get("code_challenge") || req.Form.Get("code") != "fixture-browser-code" || req.Form.Get("redirect_uri") != auth.Get("redirect_uri") {
			t.Fatal("PKCE binding")
		}
		if revoke {
			api(oauthRoot+"/cancel", handle, 200)
		}
		if wrongScope {
			return reply(200, strings.ReplaceAll(tokenReply, spotifyScope, "unrelated")), nil
		}
		return reply(200, tokenReply), nil
	})
	revoke = true
	start()
	callback(query(), "invalid")
	revoke = false
	wrongScope = true
	start()
	callback(query(), "denied")
	wrongScope = false
	v.reject = true
	start()
	callback(query(), "unsaved")
	if !a.info["spotify"].Shared || decodeGrant(a.manual["spotify"]).Access != "fixture-prior-access" {
		t.Fatal("failed login replaced existing credentials")
	}
	v.reject = false
	start()
	callback(query(), "saved")
	callback(query(), "invalid")
	if calls != 4 || a.info["spotify"].Shared || !a.info["spotify"].AutoRefresh || api(oauthRoot+"/poll", handle, 200)["status"] != "saved" {
		t.Fatal("unexpected final status")
	}
	raw, err := os.ReadFile(spotifyClientFile)
	if err != nil || string(raw) != `"`+testSpotifyID+`"` {
		t.Fatal("only the application ID should be on disk")
	}
	restored := newAccounts(v)
	if _, state := restored.spotifyAccess(context.Background(), 0, false); state != "saved" || calls != 5 || decodeGrant(v.values["spotify"]).Refresh != "fixture-rotated-refresh" {
		t.Fatal("automatic refresh after restart")
	}
	start()
	api("/api/v1/accounts/spotify/logout", "{}", 200)
	callback(query(), "invalid")
	if v.values["spotify"] != "" || api(oauthRoot, "", 200)["client_id"] != testSpotifyID {
		t.Fatal("logout should retain only the public application ID")
	}
}
