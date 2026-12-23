package main

import (
	"encoding/json"
	"net/http"
	"os"
	"slices"
	"sync"

	"github.com/gin-gonic/gin"
	"github.com/guohuiyuan/go-music-api/service"
)

var defaultSources = []string{"netease", "kuwo", "migu"}

type sourceConfig struct {
	mu      sync.RWMutex
	path    string
	enabled []string
}

func validSources(ids []string) bool {
	known := service.GetAllSourceNames()
	if len(ids) == 0 || len(ids) > len(known) {
		return false
	}
	for i, id := range ids {
		if !slices.Contains(known, id) || slices.Contains(ids[:i], id) {
			return false
		}
	}
	return true
}

func newSources(path string) *sourceConfig {
	cfg := &sourceConfig{path: path, enabled: defaultSources}
	var ids []string
	if raw, err := os.ReadFile(path); err == nil && json.Unmarshal(raw, &ids) == nil && validSources(ids) {
		cfg.enabled = ids
	}
	return cfg
}

func (p *sourceConfig) list() []string {
	p.mu.RLock()
	defer p.mu.RUnlock()
	return slices.Clone(p.enabled)
}

func (p *sourceConfig) save(key string) gin.HandlerFunc {
	return func(c *gin.Context) {
		if c.GetHeader("X-Music-Client") != key {
			fail(c, 403, "请从本机 Music 页面管理音源")
			return
		}
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 2048)
		var input struct {
			Sources []string `json:"sources"`
		}
		if c.ShouldBindJSON(&input) != nil || !validSources(input.Sources) {
			fail(c, 400, "请至少选择一个有效音源，不能重复")
			return
		}
		p.mu.Lock()
		defer p.mu.Unlock()
		if err := writeOptions(p.path, input.Sources); err != nil {
			fail(c, 500, "音源设置保存失败，请检查配置目录权限")
			return
		}
		p.enabled = input.Sources
		success(c, gin.H{"enabled_sources": p.enabled})
	}
}

// Only automatic queries use the configured set. Explicit sources and
// shared links still identify their platform, independent of LX settings.
func (p *sourceConfig) defaults(allowed func() []string) gin.HandlerFunc {
	return func(c *gin.Context) {
		q := c.Request.URL.Query()
		if !q.Has("sources") {
			ids := p.list()
			if allowed != nil {
				supported := allowed()
				ids = slices.DeleteFunc(ids, func(id string) bool { return !slices.Contains(supported, id) })
			}
			if len(ids) == 0 {
				fail(c, 400, "已启用的音源不支持此功能，请在「管理音源」中添加其他平台")
				return
			}
			q["sources"] = ids
			c.Request.URL.RawQuery = q.Encode()
		}
		c.Next()
	}
}
