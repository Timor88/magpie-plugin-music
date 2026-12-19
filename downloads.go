package main

import (
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/gin-gonic/gin"
)

const maxAudio = 256 << 20

var audioExtensions = []string{".mp3", ".flac", ".m4a", ".aac", ".ogg", ".wav", ".opus", ".mp4", ".ape", ".alac"}

func cleanName(name string) string {
	name = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || strings.ContainsRune("/\\:*?\"<>|", r) {
			return '_'
		}
		return r
	}, name)
	name = strings.Trim(name, ". ")
	if name == "" {
		return "Music"
	}
	runes := []rune(name)
	return string(runes[:min(len(runes), 55)])
}

// Publish only complete files. A hard link fails if another request already used this name.
func writeTrack(dir, title, ext string, body io.Reader) (string, error) {
	if !slices.Contains(audioExtensions, ext) {
		return "", errors.New("不支持的音频格式")
	}
	if err := os.MkdirAll(dir, 0700); err != nil {
		return "", err
	}
	tmp, err := os.CreateTemp(dir, ".music-*")
	if err != nil {
		return "", err
	}
	defer os.Remove(tmp.Name())
	n, err := io.Copy(tmp, io.LimitReader(body, maxAudio+1))
	closeErr := tmp.Close()
	if err != nil {
		return "", err
	}
	if closeErr != nil {
		return "", closeErr
	}
	if n == 0 || n > maxAudio {
		return "", errors.New("文件为空或超过 256 MiB")
	}
	title = cleanName(title)
	for i := 1; i <= 999; i++ {
		name := title
		if i > 1 {
			name += fmt.Sprintf(" (%d)", i)
		}
		target := filepath.Join(dir, name+ext)
		if err = os.Link(tmp.Name(), target); !errors.Is(err, os.ErrExist) {
			return target, err
		}
	}
	return "", errors.New("同名文件过多")
}

func saveTrack(addr, dir string) gin.HandlerFunc {
	client := &http.Client{Timeout: 4 * time.Minute, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	return func(c *gin.Context) {
		req, err := http.NewRequestWithContext(c.Request.Context(), "GET", "http://"+addr+"/api/v1/music/stream?"+c.Request.URL.RawQuery, nil)
		if err != nil {
			fail(c, 400, "下载参数有误")
			return
		}
		res, err := client.Do(req)
		if err != nil {
			fail(c, 502, "音频请求失败")
			return
		}
		defer res.Body.Close()
		ct := res.Header.Get("Content-Type")
		if res.StatusCode != 200 || strings.HasPrefix(ct, "text/") || strings.Contains(ct, "json") {
			fail(c, 502, "平台没有返回可下载的音频")
			return
		}
		_, params, _ := mime.ParseMediaType(res.Header.Get("Content-Disposition"))
		ext := strings.ToLower(filepath.Ext(params["filename"]))
		name := c.Query("name")
		if name == "" {
			name = c.Query("source") + "-" + c.Query("id")
		}
		if artist := c.Query("artist"); artist != "" {
			name += " - " + artist
		}
		file, err := writeTrack(dir, name, ext, res.Body)
		if err != nil {
			fail(c, 500, "保存失败，请检查下载目录权限、音频格式和文件大小")
			return
		}
		success(c, gin.H{"path": file, "quality": res.Header.Get("X-Audio-Quality")})
	}
}

func listTracks(dir string) gin.HandlerFunc {
	type track struct {
		Name     string `json:"name"`
		Size     int64  `json:"size"`
		Modified int64  `json:"modified"`
	}
	return func(c *gin.Context) {
		files, err := os.ReadDir(dir)
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			fail(c, 500, "下载目录不可读")
			return
		}
		rows := []track{}
		for _, f := range files {
			if !slices.Contains(audioExtensions, strings.ToLower(filepath.Ext(f.Name()))) {
				continue
			}
			if info, err := f.Info(); err == nil && info.Mode().IsRegular() {
				rows = append(rows, track{f.Name(), info.Size(), info.ModTime().Unix()})
			}
		}
		slices.SortFunc(rows, func(a, b track) int { return int(b.Modified - a.Modified) })
		success(c, gin.H{"files": rows[:min(len(rows), 100)]})
	}
}
