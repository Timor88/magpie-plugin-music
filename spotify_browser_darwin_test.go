//go:build darwin && cgo

package main

import (
	"context"
	"crypto/rand"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Run the real loopback server, browser UI and Keychain in an isolated
// profile. Only the provider and OS browser handoff are test doubles.
func TestSpotifyBrowserKeychain(t *testing.T) {
	if os.Getenv("MUSIC_TEST_KEYCHAIN") != "1" {
		t.Skip("opt-in Chrome and Keychain integration")
	}
	root, _ := os.Getwd()
	t.Chdir(t.TempDir())
	v := keychainVault("magpie.music.test." + rand.Text())
	t.Cleanup(func() {
		if err := v.put("spotify", ""); err != nil {
			t.Error(err)
		}
	})
	a := newAccounts(v)
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := listener.Addr().String()
	ctx, cancel := context.WithTimeout(context.Background(), 70*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "node", filepath.Join(root, "tests", "spotify-browser.mjs"), "http://"+addr)
	cmd.Dir = root
	cmd.Stderr = os.Stderr
	cmd.Stdout = os.Stdout
	launch, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	a.openOAuth = func(link string) error { _, e := fmt.Fprintln(launch, link); return e }
	manualTransport(t, func(req *http.Request) (*http.Response, error) {
		if req.URL.String() == "https://accounts.spotify.com/api/token" && req.ParseForm() == nil {
			switch req.Form.Get("grant_type") {
			case "authorization_code":
				if req.Form.Get("code") == "fixture-browser-code" && req.Form.Get("client_id") == testSpotifyID && req.Form.Get("redirect_uri") == "http://"+addr+spotifyCallback && len(req.Form.Get("code_verifier")) >= 43 {
					return reply(200, tokenReply), nil
				}
			case "refresh_token":
				if req.Form.Get("refresh_token") == "fixture-test-refresh" {
					return reply(200, `{"access_token":"fixture-new-access","refresh_token":"fixture-rotated-refresh","expires_in":3600}`), nil
				}
			}
		}
		if req.URL.Host == "api.spotify.com" && req.URL.Path == "/v1/me/playlists" && req.Header.Get("Authorization") == "Bearer fixture-new-access" {
			return reply(200, `{"items":[]}`), nil
		}
		return reply(400, `{}`), nil
	})
	server := &http.Server{Handler: configuredRoutes(addr, t.TempDir(), "auto", a)}
	go server.Serve(listener)
	defer server.Close()
	if err := cmd.Run(); err != nil {
		t.Fatal(err)
	}
	restored := newAccounts(v)
	grant := decodeGrant(restored.manual["spotify"])
	if grant.Refresh != "fixture-rotated-refresh" || grant.Access != "fixture-new-access" || !restored.info["spotify"].AutoRefresh || restored.info["spotify"].Shared {
		t.Fatal("keychain restoration failed")
	}
	files, _ := os.ReadDir(".")
	for _, file := range files {
		if file.IsDir() {
			continue
		}
		data, _ := os.ReadFile(file.Name())
		if strings.Contains(string(data), "fixture") {
			t.Fatal("credential leaked to disk")
		}
	}
}
