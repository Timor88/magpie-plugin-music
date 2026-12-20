package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/gin-gonic/gin"
)

type musicOptions struct {
	DownloadDir string `json:"downloadDir"`
	Quality     string `json:"quality"`
	Port        int    `json:"port"`
}

type settingsPanel struct {
	current    musicOptions
	defaultDir string
	save       func(musicOptions) error
	mu         sync.Mutex
	restarting bool
}

func newSettings(addr, dir, quality string) *settingsPanel {
	_, port, _ := net.SplitHostPort(addr)
	number, _ := strconv.Atoi(port)
	home, _ := os.UserHomeDir()
	return &settingsPanel{current: musicOptions{dir, quality, number}, defaultDir: filepath.Join(home, "Music", "Magpie")}
}

// Only the plugin host supplies the installation path. Never accept a command,
// a plugin spec or arbitrary option keys from a web client.
func magpieWriter(plugin string) func(musicOptions) error {
	if !filepath.IsAbs(plugin) {
		return nil
	}
	cli := "/Applications/magpie.app/Contents/MacOS/magpie"
	if _, err := os.Stat(cli); err != nil {
		cli, err = exec.LookPath("magpie")
		if err != nil || !filepath.IsAbs(cli) {
			return nil
		}
	}
	if filepath.Base(plugin) == "magpie-plugin-music" && filepath.Base(filepath.Dir(plugin)) == "node_modules" {
		plugin = "magpie-plugin-music"
	}
	return func(next musicOptions) error {
		ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
		defer cancel()
		get := exec.CommandContext(ctx, cli, "plugin", "options", plugin)
		previous, err := get.Output()
		if err != nil {
			return err
		}
		data, err := mergeOptions(previous, next)
		if err != nil {
			return err
		}
		return exec.CommandContext(ctx, cli, "plugin", "options", plugin, string(data)).Run()
	}
}

// The CLI may print a short explanation before its suggested JSON object.
func mergeOptions(previous []byte, next musicOptions) ([]byte, error) {
	i := bytes.IndexByte(previous, '{')
	var fields map[string]json.RawMessage
	if i < 0 || json.Unmarshal(previous[i:], &fields) != nil || fields == nil {
		return nil, errors.New("unrecognized Music options")
	}
	data, _ := json.Marshal(next)
	if err := json.Unmarshal(data, &fields); err != nil {
		return nil, err
	}
	return json.Marshal(fields)
}

func (p *settingsPanel) validate(next *musicOptions) error {
	if !slices.Contains([]string{"auto", "standard", "high", "lossless", "hires", "preview"}, next.Quality) {
		return errors.New("请选择有效的默认音质")
	}
	if next.Port != p.current.Port {
		if next.Port < 1024 || next.Port > 65535 || slices.Contains([]int{1719, 1720, 1723, 2049, 3659, 4045, 5060, 5061, 6000, 6566, 6665, 6666, 6667, 6668, 6669, 6697, 10080}, next.Port) {
			return errors.New("请使用浏览器允许的 1024 至 65535 端口")
		}
		socket, err := net.Listen("tcp4", "127.0.0.1:"+strconv.Itoa(next.Port))
		if err != nil {
			return errors.New("这个端口已被占用或不可用，请换一个")
		}
		socket.Close()
	}
	dir := strings.TrimSpace(next.DownloadDir)
	if dir == "" {
		dir = p.defaultDir
	}
	if strings.HasPrefix(dir, "~/") {
		home, err := os.UserHomeDir()
		if err != nil {
			return errors.New("无法获取个人目录，请填写绝对路径")
		}
		dir = filepath.Join(home, dir[2:])
	}
	if !filepath.IsAbs(dir) || strings.IndexFunc(dir, unicode.IsControl) >= 0 || len(dir) > 2048 {
		return errors.New("请填写绝对路径或以 ~/ 开头的下载目录")
	}
	dir = filepath.Clean(dir)
	if filepath.Dir(dir) == dir {
		return errors.New("请指定一个文件夹，不能使用磁盘根目录")
	}
	next.DownloadDir = dir
	return nil
}

func verifyDirectory(dir string) error {
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, ".music-check-")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if err := f.Close(); err != nil {
		return err
	}
	link := f.Name() + ".link"
	if err := os.Link(f.Name(), link); err != nil {
		return err
	}
	return os.Remove(link)
}

func (p *settingsPanel) register(r *gin.Engine, key string) {
	g := r.Group("/api/v1/settings", func(c *gin.Context) {
		if c.GetHeader("X-Music-Client") != key {
			fail(c, 403, "请刷新 Music 页面")
			return
		}
		c.Next()
	})
	g.GET("", func(c *gin.Context) {
		success(c, gin.H{"options": p.current, "defaultDir": p.defaultDir, "editable": p.save != nil, "pid": os.Getpid()})
	})
	g.POST("", func(c *gin.Context) {
		if p.save == nil {
			fail(c, 409, "无法连接 Magpie 配置，请从 Magpie 启动插件")
			return
		}
		if c.ContentType() != "application/json" {
			fail(c, 415, "需要 JSON 格式")
			return
		}
		var next musicOptions
		dec := json.NewDecoder(http.MaxBytesReader(c.Writer, c.Request.Body, 8192))
		dec.DisallowUnknownFields()
		if dec.Decode(&next) != nil || dec.Decode(new(any)) != io.EOF {
			fail(c, 400, "设置格式不正确")
			return
		}
		if !p.mu.TryLock() {
			fail(c, 409, "正在保存设置")
			return
		}
		defer p.mu.Unlock()
		if p.restarting {
			fail(c, 409, "正在重启，请稍后刷新")
			return
		}
		if err := p.validate(&next); err != nil {
			fail(c, 400, err.Error())
			return
		}
		if next == p.current {
			success(c, gin.H{"restart": false})
			return
		}
		if next.DownloadDir != p.current.DownloadDir {
			if err := verifyDirectory(next.DownloadDir); err != nil {
				fail(c, 400, "下载目录不可用，请检查文件夹权限和硬链接支持")
				return
			}
		}
		if err := p.save(next); err != nil {
			fail(c, 503, "未能保存到 Magpie，请检查插件选项后重试")
			return
		}
		p.restarting = true
		success(c, gin.H{"restart": true})
	})
}
