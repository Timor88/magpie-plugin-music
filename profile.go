package main

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/guohuiyuan/music-lib/bilibili"
	"github.com/guohuiyuan/music-lib/kugou"
	"github.com/guohuiyuan/music-lib/netease"
	"github.com/guohuiyuan/music-lib/qq"
)

// The account endpoints must never forward account headers through redirects.
func readAccount(req *http.Request, cookie, ref, agent string, target any) bool {
	req.Header.Set("Cookie", cookie)
	req.Header.Set("Referer", ref)
	if agent != "" {
		req.Header.Set("User-Agent", agent)
	}
	client := http.Client{Timeout: 15 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	res, err := client.Do(req)
	if err != nil {
		return false
	}
	defer res.Body.Close()
	return res.StatusCode == 200 && json.NewDecoder(io.LimitReader(res.Body, 1<<20)).Decode(target) == nil
}

// Do not treat a failed network check or lack of VIP privileges as a logout.
func probeAccount(ctx context.Context, s, cookie string) accountInfo {
	out := accountInfo{Source: s, State: "unknown"}
	var vip bool
	var err error
	switch s {
	case "netease":
		// One account lookup gives both answers without requesting the user's playlists.
		params, key := netease.EncryptWeApi(`{"csrf_token":""}`)
		form := url.Values{"params": {params}, "encSecKey": {key}}
		req, _ := http.NewRequestWithContext(ctx, "POST", netease.UserAccountAPI, strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		var r struct {
			Code    int
			Profile *struct {
				UserID  int64
				VipType *int
			}
		}
		if !readAccount(req, cookie, netease.Referer, "", &r) {
			return out
		}
		if r.Code == 301 || (r.Code == 200 && r.Profile == nil) {
			out.State = "expired"
			return out
		}
		if r.Code != 200 || r.Profile.UserID == 0 {
			return out
		}
		out.State = "verified"
		if r.Profile.VipType == nil {
			return out
		}
		vip = *r.Profile.VipType != 0
	case "qq":
		// QQ and Kugou infer membership through quality and entitlement probes.
		// A negative result doesn't distinguish a free account from expiry.
		vip, err = qq.New(cookie).IsVipAccount()
	case "kugou":
		vip, err = kugou.New(cookie).IsVipAccount()
	case "bilibili":
		req, _ := http.NewRequestWithContext(ctx, "GET", "https://api.bilibili.com/x/web-interface/nav", nil)
		var r struct {
			Code int
			Data struct {
				IsLogin            bool
				VipStatus, VipType int
			}
		}
		if !readAccount(req, cookie, bilibili.Referer, bilibili.UserAgent, &r) {
			return out
		}
		if r.Code == -101 {
			out.State = "expired"
			return out
		}
		if r.Code != 0 || !r.Data.IsLogin {
			return out
		}
		out.State = "verified"
		vip = r.Data.VipStatus == 1 && r.Data.VipType > 0
	}
	if err == nil {
		out.VIP = &vip
		if vip {
			out.State = "verified"
		}
	}
	return out
}
