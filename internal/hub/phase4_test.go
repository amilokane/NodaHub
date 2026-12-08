package hub_test

import (
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"github.com/orbishub/orbishub/internal/model"
	"io"
	"net/http"
	"strings"
	"testing"
)

func TestPhase4PortalAndAccess(t *testing.T) {
	f := setup(t)
	f.request("GET", "/api/users", "", 401, nil)
	f.login("first-password", 200)
	n, e := f.store.CreateNode(model.Node{Enabled: true, Name: "edge", Tags: []string{"eu"}, Host: "example.org"})
	if e != nil {
		t.Fatal(e)
	}
	for j, proto := range []string{"vmess", "vless"} {
		_, e = f.store.CreateInbound(model.Inbound{NodeID: n.ID, KernelType: []string{"xray", "singbox"}[j], Name: proto, Protocol: proto, Enabled: true, Port: 443 + j, ConfigJSON: "{}"})
		if e != nil {
			t.Fatal(e)
		}
	}
	var u model.User
	raw := f.request("POST", "/api/users", `{"username":"alice","traffic_limit":100}`, 201, &u)
	if b, e := hex.DecodeString(u.SubToken); e != nil || len(b) != 32 || u.Password == "" || u.UUID == "" || !strings.Contains(raw, `"protocols":[]`) {
		t.Fatal(raw)
	}
	id := fmt.Sprintf("/api/users/%d", u.ID)
	f.request("GET", id, "", 200, &u)
	var us []model.User
	f.request("GET", "/api/users", "", 200, &us)
	if len(us) != 1 {
		t.Fatal(us)
	}
	portal := func(status string, count int) {
		t.Helper()
		var data struct {
			Status    string
			Endpoints []struct {
				Name string
				URI  string
			}
			URLs map[string]string
		}
		raw := f.request("GET", "/api/public/sub/"+u.SubToken, "", 200, &data)
		if data.Endpoints == nil || len(data.Endpoints) != count || data.Status != status || strings.Contains(raw, u.Password) || strings.Contains(raw, n.Token) && n.Token != "" {
			t.Fatal(raw)
		}
		for _, format := range []string{"auto", "mihomo", "singbox", "uri", "base64", "egern", "surge", "loon"} {
			if data.URLs[format] == "" {
				t.Fatalf("missing %s subscription link", format)
			}
		}
		if count == 1 && data.Endpoints[0].Name != "vless" {
			t.Fatal(raw)
		}
	}
	portal("active", 2)
	for _, tc := range []struct {
		policy string
		count  int
	}{{`{"mode":"filtered","tags":["eu"],"protocols":["vless"]}`, 1}, {`{"mode":"filtered","node_ids":[99],"inbound_ids":[2]}`, 0}, {`{"mode":"filtered"}`, 0}, {`{"mode":"all"}`, 2}} {
		f.request("PUT", id, `{"policy":`+tc.policy+`}`, 200, &u)
		portal("active", tc.count)
		ins, _ := f.store.ListInboundsByNode(n.ID)
		auth, e := f.store.AuthorizedUsers(n, ins)
		if e != nil || len(auth) != tc.count {
			t.Fatal(auth, e)
		}
	}
	old := u.SubToken
	f.request("POST", id+"/reset-token", "", 200, &u)
	if old == u.SubToken {
		t.Fatal("token unchanged")
	}
	f.request("GET", "/api/public/sub/"+old, "", 404, nil)
	f.request("GET", "/sub/"+old, "", 404, nil)
	f.request("PUT", "/api/settings", `{"sub_path":"my/feed"}`, 200, nil)
	admin := f.token
	f.token = ""
	portal("active", 2)
	path := "/my/feed/" + u.SubToken
	fetch := func(ua, accept, q string) (string, http.Header) {
		t.Helper()
		req, _ := http.NewRequest("GET", f.url+path+q, nil)
		req.Header.Set("User-Agent", ua)
		req.Header.Set("Accept", accept)
		res, e := f.client.Do(req)
		if e != nil {
			t.Fatal(e)
		}
		defer res.Body.Close()
		b, e := io.ReadAll(res.Body)
		if e != nil || res.StatusCode != 200 {
			t.Fatal(string(b), e)
		}
		return string(b), res.Header
	}
	if b, _ := fetch("Browser", "text/html", ""); b != "SPA fixture" {
		t.Fatal(b)
	}
	for _, tc := range []struct{ ua, accept, q, marker string }{{"Clash", "*/*", "", "proxy-groups:"}, {"sing-box", "application/json", "", `"outbounds"`}, {"Browser", "text/html", "?format=uri", "vless://"}, {"Clash", "text/html", "?download=1", "proxies:"}, {"Shadowrocket", "text/html", "?raw=1", ""}} {
		b, h := fetch(tc.ua, tc.accept, tc.q)
		if !strings.Contains(b, tc.marker) || h.Get("Subscription-Userinfo") != "upload=0; download=0; total=100; expire=0" || h.Get("Profile-Update-Interval") != "24" || h.Get("Content-Disposition") == "" {
			t.Fatal(tc, h, b)
		}
		if tc.marker == "" {
			raw, e := base64.StdEncoding.DecodeString(b)
			if e != nil || !strings.Contains(string(raw), "vmess://") {
				t.Fatal(e, b)
			}
		}
	}
	f.token = admin
	if _, e = f.store.DB.Exec(`UPDATE users SET upload_used=40,download_used=60,traffic_used=100 WHERE id=?`, u.ID); e != nil {
		t.Fatal(e)
	}
	token := u.SubToken
	f.request("PUT", id, `{"sub_token":"forged","traffic_used":1,"upload_used":0,"download_used":0,"password":"forged","remark":"updated"}`, 200, nil)
	var persisted model.User
	f.request("GET", id, "", 200, &persisted)
	if persisted.SubToken != token || persisted.TrafficUsed != 100 || persisted.UploadUsed != 40 || persisted.DownloadUsed != 60 || persisted.Password != u.Password || persisted.Remark != "updated" {
		t.Fatal("user field allowlist not enforced")
	}
	portal("exhausted", 0)
	if b, h := fetch("Clash", "", "?format=uri"); b != "" || !strings.Contains(h.Get("Subscription-Userinfo"), "upload=40") {
		t.Fatal(h, b)
	}
	f.request("POST", id+"/reset-traffic", "", 200, &u)
	if u.TrafficUsed+u.UploadUsed+u.DownloadUsed != 0 {
		t.Fatal(u)
	}
	portal("active", 2)
	f.request("PUT", id, `{"expire_at":1}`, 200, &u)
	portal("expired", 0)
	f.request("PUT", id, `{"enabled":false}`, 200, &u)
	portal("disabled", 0)
	f.request("GET", path, "", 403, nil)
	f.request("DELETE", id, "", 200, nil)
	f.request("GET", id, "", 404, nil)
	f.request("GET", "/api/public/sub/"+u.SubToken, "", 404, nil)
}
func TestPhase4Templates(t *testing.T) {
	f := setup(t)
	f.login("first-password", 200)
	path := "/api/templates"
	f.request("POST", path, `{"format":"other"}`, 400, nil)
	f.request("POST", path, `{"format":"singbox","content":"bad"}`, 400, nil)
	var ts []model.SubTemplate
	for _, format := range []string{"mihomo", "singbox", "singbox"} {
		b, _ := json.Marshal(model.SubTemplate{Name: format, Content: "{}", Format: format, IsDefault: true})
		f.request("POST", path, string(b), 201, nil)
	}
	f.request("GET", path, "", 200, &ts)
	if len(ts) != 3 || !ts[0].IsDefault || ts[1].IsDefault || !ts[2].IsDefault {
		t.Fatal(ts)
	}
	p := fmt.Sprintf("%s/%d", path, ts[1].ID)
	f.request("PUT", p, `{"name":"changed","is_default":true}`, 200, nil)
	v, e := f.store.DefaultTemplate("singbox")
	if e != nil || v.Name != "changed" {
		t.Fatal(v, e)
	}
	f.request("DELETE", p, "", 200, nil)
	f.request("PUT", p, `{}`, 404, nil)
}
