package hub_test

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/orbishub/orbishub/internal/config"
	"github.com/orbishub/orbishub/internal/db"
	"github.com/orbishub/orbishub/internal/hub"
	"github.com/orbishub/orbishub/internal/model"
)

func TestWebMountServesConsoleAndSubscription(t *testing.T) {
	store, err := db.Open(filepath.Join(t.TempDir(), "mount.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	settings, err := store.GetAll()
	if err != nil {
		t.Fatal(err)
	}
	settings.HubPublicURL = "https://host.example/tools/hub/"
	if err = store.SetManyWithProbeChanges(settings, nil); err != nil {
		t.Fatal(err)
	}
	user, err := store.CreateUser(model.User{Username: "reader", Enabled: true})
	if err != nil {
		t.Fatal(err)
	}
	files := fstest.MapFS{
		"index.html":     {Data: []byte(`<html><head><base href="/"><script type="module" src="./assets/main.js"></script></head></html>`)},
		"assets/main.js": {Data: []byte("console.log('main')")},
	}
	s := hub.NewServer(config.HubConfig{}, store, files)
	request := func(path, accept string) *httptest.ResponseRecorder {
		t.Helper()
		r := httptest.NewRequest(http.MethodGet, path, nil)
		r.Header.Set("Accept", accept)
		w := httptest.NewRecorder()
		s.ServeHTTP(w, r)
		return w
	}
	const mount = "/tools/hub"
	for _, prefix := range []string{"", mount} {
		for _, path := range []string{"/", "/login", "/hosts/12", "/sub/" + user.SubToken} {
			w := request(prefix+path, "text/html")
			if w.Code != 200 || !strings.Contains(w.Body.String(), `<base href="/tools/hub/">`) {
				t.Fatalf("index at %s%s: %d %s", prefix, path, w.Code, w.Body)
			}
		}
		if w := request(prefix+"/assets/main.js", "*/*"); w.Code != 200 || w.Body.String() != "console.log('main')" {
			t.Fatalf("asset at %s: %d %s", prefix, w.Code, w.Body)
		}
		if w := request(prefix+"/api/settings", "application/json"); w.Code != 401 {
			t.Fatalf("settings at %s: %d", prefix, w.Code)
		}
		if w := request(prefix+"/ws/agent", "*/*"); w.Code != 401 {
			t.Fatalf("agent gateway at %s: %d", prefix, w.Code)
		}
		if w := request(prefix+"/api/public/sub/"+user.SubToken, "application/json"); w.Code != 200 || !strings.Contains(w.Body.String(), settings.HubPublicURL+"sub/"+user.SubToken) {
			t.Fatalf("public subscription at %s: %d %s", prefix, w.Code, w.Body)
		}
		if w := request(prefix+"/sub/"+user.SubToken+"?format=uri", "*/*"); w.Code != 200 || w.Header().Get("Subscription-Userinfo") == "" {
			t.Fatalf("raw subscription at %s: %d", prefix, w.Code)
		}
	}
}

func TestWebMountFollowsSettingsAndRestore(t *testing.T) {
	f := setup(t)
	f.login("first-password", 200)
	f.request("PUT", "/api/settings", `{"hub_public_url":"https://host.example/first"}`, 200, nil)
	backup := f.request("GET", "/first/api/backup/export", "", 200, nil)
	f.request("PUT", "/first/api/settings", `{"hub_public_url":"https://host.example/second"}`, 200, nil)
	f.request("POST", "/second/api/backup/restore", backup, 200, nil)
	var settings model.SystemSettings
	f.request("GET", "/first/api/settings", "", 200, &settings)
	if settings.HubPublicURL != "https://host.example/first" {
		t.Fatal(settings.HubPublicURL)
	}
	for _, path := range []string{"//other", "/%2Fother", "/a/%2e%2e", "/%5cother", "/%0a"} {
		f.request("PUT", "/api/settings", `{"hub_public_url":"https://host.example`+path+`"}`, 400, nil)
	}
	path := "/team/" + url.PathEscape("测试")
	f.request("PUT", "/api/settings", `{"hub_public_url":"https://host.example`+path+`"}`, 200, nil)
	f.request("GET", path+"/api/settings", "", 200, &settings)
}
