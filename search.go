package main

import (
	"slices"
	"strings"
	"sync"

	"github.com/gin-gonic/gin"

	"github.com/guohuiyuan/go-music-api/service"
	"github.com/guohuiyuan/music-lib/model"
)

func search(c *gin.Context) {
	q := strings.TrimSpace(c.Query("q"))
	if q == "" {
		q = strings.TrimSpace(c.Query("keyword"))
	}
	if isLink(q) {
		resolveLink(c, q, "auto", true)
		return
	}
	kind := c.Query("type")
	sources := c.QueryArray("sources")
	if len(sources) == 1 && kind == "album" && !slices.Contains(service.GetAlbumSourceNames(), sources[0]) {
		fail(c, 400, service.GetSourceDescription(sources[0])+" 不支持专辑搜索，请切换平台")
		return
	}
	data := gin.H{"songs": nil, "playlists": nil, "albums": nil}
	var failed []string
	switch kind {
	case "album", "playlist":
		lookup := service.GetPlaylistSearchFunc
		if kind == "album" {
			lookup = service.GetAlbumSearchFunc
		}
		data[kind+"s"], failed = searchSources(q, sources, lookup, func(row *model.Playlist, source string) { row.Source = source })
	default:
		kind = "song"
		data["songs"], failed = searchSources(q, sources, service.GetSearchFunc, func(row *model.Song, source string) { row.Source = source })
	}
	data["type"] = kind
	if len(failed) == len(sources) {
		names := make([]string, len(failed))
		for i, s := range failed {
			names[i] = service.GetSourceDescription(s)
		}
		fail(c, 502, strings.Join(names, "、")+" 搜索请求失败，请稍后重试或更换来源")
		return
	}
	if len(failed) > 0 {
		data["failed_sources"] = failed
	}
	success(c, data)
}

// Read each provider once and combine in request order. Never return raw
// provider errors, which can include URLs and account-specific parameters.
func searchSources[T any, F ~func(string) ([]T, error)](q string, sources []string, lookup func(string) F, tag func(*T, string)) ([]T, []string) {
	type batch struct {
		rows []T
		ok   bool
	}
	batches := make([]batch, len(sources))
	var wg sync.WaitGroup
	for i, s := range sources {
		wg.Go(func() {
			fn := lookup(s)
			if fn == nil {
				return
			}
			rows, err := fn(q)
			if err != nil {
				return
			}
			for j := range rows {
				tag(&rows[j], s)
			}
			batches[i] = batch{rows, true}
		})
	}
	wg.Wait()
	rows := []T{}
	var failed []string
	for i, b := range batches {
		if !b.ok {
			failed = append(failed, sources[i])
			continue
		}
		rows = append(rows, b.rows...)
	}
	return rows, failed
}
