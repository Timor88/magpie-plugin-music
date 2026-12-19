package main

import (
	"encoding/json"
	"errors"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/guohuiyuan/go-music-api/service"
	"github.com/guohuiyuan/music-lib/model"
)

type testVault struct {
	values map[string]string
	reject bool
}

func (v *testVault) get(s string) (string, error) { return v.values[s], nil }
func (v *testVault) put(s, c string) error {
	if v.reject {
		return errors.New("secret-error")
	}
	v.values[s] = c
	return nil
}

type testScanner struct {
	beforeResult func()
	result       model.QRLoginResult
}

func (*testScanner) CreateQRLogin() (*model.QRLoginSession, error) {
	return &model.QRLoginSession{Key: "secret-key", URL: "https://music.163.com/login", ExpiresAt: time.Now().Unix() + 90}, nil
}
func (f *testScanner) CheckQRLogin(key string) (*model.QRLoginResult, error) {
	if key != "secret-key" {
		return nil, errors.New("secret-wrong-key")
	}
	if f.beforeResult != nil {
		f.beforeResult()
	}
	return &f.result, nil
}

func TestAccountLifecycle(t *testing.T) {
	const prefix = "/api/v1/accounts"
	const cookie = "MUSIC_U=secret-cookie"
	v := &testVault{values: map[string]string{}}
	a := newAccounts(v)
	t.Cleanup(func() { service.CM.SetAll(map[string]string{"netease": ""}) })
	fake := &testScanner{result: model.QRLoginResult{Status: model.QRLoginStatusSuccess, Cookie: cookie, Message: "secret-message", Extra: map[string]string{"secret": "secret-data"}}}
	a.scannerFor = func(string) scanner { return fake }
	r := configuredRoutes(testHost, t.TempDir(), "auto", a)
	index := call(r, "GET", "/", "", "")
	key := regexp.MustCompile(`data-client="([A-Z2-7]+)"`).FindStringSubmatch(index.Body.String())[1]
	for _, auth := range []string{"", "local", "expired"} {
		if call(r, "GET", prefix, "", auth).Code != 403 || call(r, "POST", prefix+"/netease/logout", "", auth).Code != 403 {
			t.Fatal("unprotected account route")
		}
	}
	if call(r, "GET", prefix, "https://example.org", key).Code != 403 {
		t.Fatal("accepted remote origin")
	}
	post := func(action, body string, code int) string {
		t.Helper()
		req := httptest.NewRequest("POST", "http://"+testHost+prefix+"/netease/"+action, strings.NewReader(body))
		req.Header.Set("Origin", "null")
		req.Header.Set("X-Music-Client", key)
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		if w.Code != code || strings.Contains(w.Body.String(), "secret") || w.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("unsafe or unexpected %s response (%d)", action, w.Code)
		}
		return w.Body.String()
	}
	start := func() string {
		var result struct{ Data struct{ ID, Image string } }
		b := post("start", `{"method":"netease"}`, 200)
		if json.Unmarshal([]byte(b), &result) != nil || result.Data.ID == "" || !strings.HasPrefix(result.Data.Image, "data:image/png;base64,") {
			t.Fatal("missing session")
		}
		return `{"id":"` + result.Data.ID + `"}`
	}
	post("start", `{"method":"qq_wx"}`, 400)
	old := start()
	id := start()
	if !strings.Contains(post("poll", old, 200), "expired") {
		t.Fatal("old session accepted")
	}
	post("cancel", old, 200)
	fake.result.Status = model.QRLoginStatusScanned
	if !strings.Contains(post("poll", id, 200), "scanned") || v.values["netease"] != "" {
		t.Fatal("premature authorization")
	}
	fake.result.Status = model.QRLoginStatusSuccess
	if !strings.Contains(post("poll", id, 200), `"status":"success"`) || service.CM.Get("netease") != cookie || v.values["netease"] != cookie {
		t.Fatal("login failed")
	}
	if !strings.Contains(post("poll", id, 200), "expired") {
		t.Fatal("login replay")
	}
	state := call(r, "GET", prefix, "null", key).Body.String()
	if strings.Contains(state, "secret") || !strings.Contains(state, "authorized") {
		t.Fatal("unsafe status")
	}
	service.CM.SetAll(map[string]string{"netease": ""})
	if newAccounts(v).info["netease"].State != "saved" || service.CM.Get("netease") != cookie {
		t.Fatal("restore failed")
	}
	v.reject = true
	post("logout", "{}", 503)
	if service.CM.Get("netease") != cookie {
		t.Fatal("failed delete reported locally as logout")
	}
	v.reject = false
	post("logout", "{}", 200)
	if v.values["netease"] != "" || service.CM.Get("netease") != "" {
		t.Fatal("logout failed")
	}
	post("check", "{}", 409)
	v.reject = true
	post("poll", start(), 503)
	v.reject = false
	fake.result.Cookie = "MUSIC_A=anonymous"
	post("poll", start(), 502)
	fake.result.Cookie = cookie
	for _, action := range []string{"cancel", "logout"} {
		id = start()
		fake.beforeResult = func() { post(action, id, 200) }
		if !strings.Contains(post("poll", id, 200), "expired") {
			t.Fatal("late response accepted")
		}
	}
	if service.CM.Get("netease") != "" || v.values["netease"] != "" {
		t.Fatal("unexpected credential persisted")
	}
}

func TestProviderCookies(t *testing.T) {
	for source, cookie := range map[string]string{"qq": "qm_keyst=example", "kugou": "token=example; userid=1", "bilibili": "SESSDATA=example", "netease": "MUSIC_U=example"} {
		if !validCookie(source, cookie) || validCookie(source, cookie+"\r\nother: example") || validCookie(source, "anonymous=1") {
			t.Error(source)
		}
	}
}
