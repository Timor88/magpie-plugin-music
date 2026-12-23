package main

import (
	"bufio"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
)

// A web profile is deliberately separate from the API grant. No WebKit session
// information is used to authenticate an API request or satisfy an MCP grant.
type spotifyWebState struct {
	State string `json:"state"`
	Open  bool   `json:"open"`
}

type spotifyWeb struct {
	mu             sync.Mutex
	binary, marker string
	current        spotifyWebState
	input          io.WriteCloser
	done           chan struct{}
}

var profileID = regexp.MustCompile("^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$")

func installedSpotifyWeb() *spotifyWeb {
	exe, err := os.Executable()
	if err != nil || runtime.GOOS != "darwin" {
		return nil
	}
	helper := filepath.Join(filepath.Dir(exe), "SpotifyWeb")
	if st, err := os.Stat(helper); err != nil || st.Mode()&0111 == 0 {
		return nil
	}
	w := &spotifyWeb{binary: helper, marker: "spotify-web.id", current: spotifyWebState{State: "off"}}
	if _, err := os.Stat(w.marker); !os.IsNotExist(err) {
		if _, err = w.command("check"); err != nil {
			w.mu.Lock()
			w.current.State = "error"
			w.mu.Unlock()
		}
	}
	return w
}

func (w *spotifyWeb) snapshot() spotifyWebState {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.current
}

func (w *spotifyWeb) profile(create bool) (string, error) {
	data, err := os.ReadFile(w.marker)
	if os.IsNotExist(err) && create {
		var id [16]byte
		rand.Read(id[:])
		id[6] = id[6]&0x0f | 0x40
		id[8] = id[8]&0x3f | 0x80
		name := fmt.Sprintf("%x-%x-%x-%x-%x", id[:4], id[4:6], id[6:8], id[8:10], id[10:])
		f, err := os.OpenFile(w.marker, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if err != nil {
			return "", err
		}
		_, err = f.WriteString(name)
		if e := f.Close(); err == nil {
			err = e
		}
		if err != nil {
			_ = os.Remove(w.marker)
		}
		return name, err
	}
	if err != nil {
		return "", err
	}
	if !profileID.Match(data) {
		return "", errors.New("invalid profile")
	}
	return string(data), nil
}

func (w *spotifyWeb) launch(create bool) error {
	id, err := w.profile(create)
	if err != nil {
		return err
	}
	cmd := exec.Command(w.binary, id)
	in, err := cmd.StdinPipe()
	if err != nil {
		return err
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		in.Close()
		return err
	}
	if err = cmd.Start(); err != nil {
		in.Close()
		out.Close()
		return err
	}
	w.input = in
	w.done = make(chan struct{})
	go func() {
		scan := bufio.NewScanner(out)
		cleared := false
		for scan.Scan() {
			w.mu.Lock()
			if w.current.State == "clearing" {
				cleared = cleared || scan.Text() == "cleared"
			} else {
				w.accept(scan.Text())
			}
			w.mu.Unlock()
		}
		_ = cmd.Wait()
		in.Close()
		w.mu.Lock()
		defer w.mu.Unlock()
		w.input = nil
		w.current = spotifyWebState{State: "error"}
		if cleared && os.Remove(w.marker) == nil {
			w.current.State = "off"
		}
		close(w.done)
	}()
	return nil
}

func (w *spotifyWeb) accept(event string) {
	switch event {
	case "verified", "unknown", "expired", "error":
		w.current.State = event
	case "form", "waiting":
		w.current.State = event
		w.current.Open = true
	case "closed":
		w.current.Open = false
		switch w.current.State {
		case "form", "waiting", "opening":
			w.current.State = "expired"
		}
	}
}

func (w *spotifyWeb) command(action string) (chan struct{}, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.current.State == "clearing" {
		return nil, errors.New("busy")
	}
	switch action {
	case "show", "check", "clear", "close":
	default:
		return nil, errors.New("unsupported command")
	}
	if w.input == nil {
		if action == "close" {
			return nil, nil
		}
		if err := w.launch(action == "show"); err != nil {
			return nil, err
		}
	}
	if _, err := io.WriteString(w.input, action+"\n"); err != nil {
		return nil, err
	}
	switch action {
	case "show":
		w.current.Open = true
		if w.current.State != "verified" && w.current.State != "form" && w.current.State != "waiting" {
			w.current.State = "opening"
		}
	case "check":
		w.current.State = "checking"
	case "clear":
		w.current.State = "clearing"
	}
	return w.done, nil
}

func (a *accounts) registerSpotifyWeb(g *gin.RouterGroup) {
	w := a.web
	if w == nil {
		return
	}
	g.GET("/spotify/web", func(c *gin.Context) { success(c, w.snapshot()) })
	for _, action := range []string{"show", "check", "clear", "close"} {
		g.POST("/spotify/web/"+action, func(c *gin.Context) {
			done, err := w.command(action)
			if err != nil {
				fail(c, 503, "无法操作 Spotify 网页窗口，请确认系统为 macOS 14 或更高版本后重试")
				return
			}
			if action == "clear" {
				select {
				case <-done:
				case <-time.After(12 * time.Second):
				case <-c.Request.Context().Done():
					return
				}
				if w.snapshot().State != "off" {
					fail(c, 503, "未能确认网页数据已清除，请稍后重试")
					return
				}
			}
			success(c, w.snapshot())
		})
	}
}
