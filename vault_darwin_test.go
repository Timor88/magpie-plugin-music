//go:build darwin && cgo

package main

import (
	"crypto/rand"
	"os"
	"testing"
)

func TestKeychainRoundtrip(t *testing.T) {
	if os.Getenv("MUSIC_TEST_KEYCHAIN") != "1" {
		t.Skip("opt-in macOS integration test")
	}
	v := keychainVault("magpie.music.test." + rand.Text())
	const source = "fixture"
	t.Cleanup(func() {
		if e := v.put(source, ""); e != nil {
			t.Error(e)
		}
	})
	for _, value := range []string{"fixture-a", "fixture-b", ""} {
		if e := v.put(source, value); e != nil {
			t.Fatal(e)
		}
		if got, e := v.get(source); e != nil || got != value {
			t.Fatalf("keychain round trip failed: %v", e)
		}
	}
}
