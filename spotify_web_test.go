package main

import (
	"os"
	"regexp"
	"strings"
	"testing"
)

func TestSpotifyWebBoundary(t *testing.T) {
	t.Chdir(t.TempDir())
	a := newAccounts(&testVault{values: map[string]string{}})
	w := &spotifyWeb{marker: "profile.id", current: spotifyWebState{State: "off"}}
	a.web = w
	r := configuredRoutes(testHost, t.TempDir(), "auto", a)
	key := regexp.MustCompile(`data-client="([A-Z2-7]+)"`).FindStringSubmatch(call(r, "GET", "/", "", "").Body.String())[1]
	const path = "/api/v1/accounts/spotify/web"
	for _, action := range []string{"show", "clear", "check", "close"} {
		for _, token := range []string{"", "local", "wrong"} {
			if call(r, "POST", path+"/"+action, "", token).Code != 403 {
				t.Fatal("allowed untrusted command")
			}
		}
		if call(r, "POST", path+"/"+action, "https://example.org", key).Code != 403 {
			t.Fatal("remote command")
		}
	}
	if _, err := w.command("open https://example.org"); err == nil {
		t.Fatal("arbitrary command")
	}
	if _, err := os.Stat(w.marker); !os.IsNotExist(err) {
		t.Fatal("profile created without login")
	}
	id, err := w.profile(true)
	if err != nil || !profileID.MatchString(id) {
		t.Fatal("invalid ID")
	}
	if restored, e := w.profile(false); e != nil || restored != id {
		t.Fatal("profile not restored")
	}
	w.accept("form")
	w.accept("verified")
	w.accept("sensitive-data")
	w.accept("closed")
	state := call(r, "GET", path, "", key)
	if state.Code != 200 || !strings.Contains(state.Body.String(), `"state":"verified"`) || strings.Contains(state.Body.String(), id) || w.current.Open {
		t.Fatal("invalid web snapshot")
	}
	if a.credential("spotify") != "" || a.info["spotify"].Shared || call(r, "GET", "/api/v1/playlist/user?source=spotify", "", "local").Code != 403 {
		t.Fatal("web login became API access")
	}
	if err := os.WriteFile(w.marker, []byte("../invalid"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := w.profile(true); err == nil {
		t.Fatal("accepted corrupt profile")
	}
}
