package main

import (
	"io"
	"net/http"
	"strings"
	"testing"
)

type searchTransport func(*http.Request) (*http.Response, error)

func (fn searchTransport) RoundTrip(r *http.Request) (*http.Response, error) { return fn(r) }

// Reproduce the old CDN response without depending on a live music catalog.
func TestNeteaseSearch(t *testing.T) {
	original := http.DefaultTransport
	t.Cleanup(func() { http.DefaultTransport = original })
	router := routes(testHost, t.TempDir(), "auto")
	for _, tc := range []struct {
		name     string
		status   int
		body     string
		want     int
		contains string
	}{
		{"public result", 200, `{"code":200,"result":{"songs":[{"name":"晴天","id":123,"privilege":{"fl":128000}}]}}`, 200, "晴天"},
		{"upstream forbidden", 403, "Forbidden", 502, "网易云音乐"},
		{"platform error", 200, `{"code":500}`, 502, "网易云音乐"},
		{"no matches", 200, `{"code":200,"result":{"songs":[]}}`, 200, "success"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			http.DefaultTransport = searchTransport(func(r *http.Request) (*http.Response, error) {
				status, body := tc.status, tc.body
				if r.URL.Path == "/api/linux/forward" {
					status, body = 403, "Forbidden"
				}
				return &http.Response{StatusCode: status, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(body)), Request: r}, nil
			})
			w := call(router, "GET", "/api/v1/music/search?q=晴天&sources=netease", "", "")
			if w.Code != tc.want || !strings.Contains(w.Body.String(), tc.contains) {
				t.Errorf("got %d %s", w.Code, w.Body)
			}
		})
	}
}

func TestSearchPreservesPartialResults(t *testing.T) {
	lookup := func(source string) func(string) ([]string, error) {
		return func(q string) ([]string, error) {
			if source == "netease" {
				return nil, io.ErrUnexpectedEOF
			}
			return []string{q}, nil
		}
	}
	rows, failed := searchSources("晴天", []string{"netease", "qq"}, lookup, func(row *string, source string) { *row = source + "-" + *row })
	if strings.Join(rows, ",") != "qq-晴天" || strings.Join(failed, ",") != "netease" {
		t.Fatalf("rows=%v failed=%v", rows, failed)
	}
}
