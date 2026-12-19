package main

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/guohuiyuan/music-lib/bilibili"
	"github.com/guohuiyuan/music-lib/kugou"
	"github.com/guohuiyuan/music-lib/model"
	"github.com/guohuiyuan/music-lib/netease"
	"github.com/guohuiyuan/music-lib/qq"
	qrcode "github.com/skip2/go-qrcode"
)

type scanner interface {
	CreateQRLogin() (*model.QRLoginSession, error)
	CheckQRLogin(string) (*model.QRLoginResult, error)
}
type wechat struct{ *qq.QQ }

func (w wechat) CreateQRLogin() (*model.QRLoginSession, error)       { return w.CreateWXQRLogin() }
func (w wechat) CheckQRLogin(k string) (*model.QRLoginResult, error) { return w.CheckWXQRLogin(k) }

// Use fresh instances. Some providers retain the last successful cookie
// in the receiver, so the library's global login functions aren't suitable.
func newScanner(method string) scanner {
	switch method {
	case "netease":
		return netease.New("")
	case "qq":
		return qq.New("")
	case "qq_wx":
		return wechat{qq.New("")}
	case "kugou":
		return kugou.New("")
	case "bilibili":
		return bilibili.New("")
	}
	return nil
}

var badImage = errors.New("invalid QR image")

func qrImage(ctx context.Context, method string, s *model.QRLoginSession) (string, error) {
	const limit = 1 << 20
	var data []byte
	var err error
	switch method {
	case "qq":
		_, b, ok := strings.Cut(s.ImageURL, ";base64,")
		if !ok || len(b) > 2*limit {
			return "", badImage
		}
		data, err = base64.StdEncoding.DecodeString(b)
	case "qq_wx":
		// The connect page URL creates a new login session. Use the image
		// corresponding to the UUID we are polling instead.
		u, e := url.Parse(s.ImageURL)
		if e != nil || u.Scheme != "https" || u.Host != "open.weixin.qq.com" || u.User != nil || !strings.HasPrefix(u.Path, "/connect/qrcode/") {
			return "", badImage
		}
		client := http.Client{Timeout: 12 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
		req, e := http.NewRequestWithContext(ctx, "GET", u.String(), nil)
		if e != nil {
			return "", badImage
		}
		resp, e := client.Do(req)
		if e != nil {
			return "", badImage
		}
		defer resp.Body.Close()
		if resp.StatusCode != 200 {
			return "", badImage
		}
		data, err = io.ReadAll(io.LimitReader(resp.Body, limit+1))
	default:
		u, e := url.Parse(s.URL)
		hosts := map[string]string{"netease": "music.163.com", "kugou": "h5.kugou.com", "bilibili": "account.bilibili.com"}
		if e != nil || u.Scheme != "https" || u.Host != hosts[method] || u.User != nil {
			return "", badImage
		}
		data, err = qrcode.Encode(s.URL, qrcode.Medium, 320)
	}
	if err != nil || len(data) > limit {
		return "", badImage
	}
	cfg, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || (format != "png" && format != "jpeg") || cfg.Width < 48 || cfg.Width > 1600 || cfg.Height < 48 || cfg.Height > 1600 {
		return "", badImage
	}
	return "data:image/" + format + ";base64," + base64.StdEncoding.EncodeToString(data), nil
}
