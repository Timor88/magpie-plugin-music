package main

import (
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestConfiguredSources(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sources.json")
	cfg := newSources(path)
	r := gin.New()
	r.POST("/sources", cfg.save("page"))
	list := func(c *gin.Context) { success(c, c.QueryArray("sources")) }
	r.GET("/search", validate, cfg.defaults(nil), list)
	r.GET("/limited", validate, cfg.defaults(func() []string { return []string{"kuwo", "netease"} }), list)
	query := func(path string, want ...string) {
		t.Helper()
		rec := call(r, "GET", path, "", "")
		var res struct{ Data []string }
		if rec.Code != 200 || json.Unmarshal(rec.Body.Bytes(), &res) != nil || !slices.Equal(res.Data, want) {
			t.Fatalf("%s: %s", path, rec.Body)
		}
	}
	save := func(key, ids string, code int) {
		t.Helper()
		req := httptest.NewRequest("POST", "/sources", strings.NewReader(`{"sources":`+ids+`}`))
		req.Header.Set("X-Music-Client", key)
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		if w.Code != code {
			t.Fatalf("save %s: %d %s", ids, w.Code, w.Body)
		}
	}
	query("/search", "netease", "kuwo", "migu")
	query("/limited", "netease", "kuwo")
	save("local", `["apple"]`, 403)
	for _, ids := range []string{`[]`, `null`, `["missing"]`, `["kuwo","kuwo"]`} {
		save("page", ids, 400)
	}
	query("/search", defaultSources...)
	save("page", `["apple","kuwo"]`, 200)
	query("/search", "apple", "kuwo")
	query("/limited", "kuwo")
	query("/search?sources=qq", "qq")
	if !slices.Equal(newSources(path).list(), []string{"apple", "kuwo"}) {
		t.Fatal("lost saved selection")
	}
	save("page", `["migu"]`, 200)
	if w := call(r, "GET", "/limited", "", ""); w.Code != 400 {
		t.Fatalf("unexpected fallback: %s", w.Body)
	}
	if err := os.WriteFile(path, []byte(`["unknown"]`), 0600); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(newSources(path).list(), defaultSources) {
		t.Fatal("invalid file must fall back to defaults")
	}
}
