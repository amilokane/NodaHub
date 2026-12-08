package hub_test

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"mime"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/orbishub/orbishub/internal/model"
)

func TestExternalEndpointAvailability(t *testing.T) {
	f := setup(t)
	regular, err := f.store.CreateUser(model.User{Username: "regular", Enabled: true})
	if err != nil {
		t.Fatal(err)
	}
	user, err := f.store.CreateUser(model.User{Username: "owner", Enabled: true, Policy: model.AccessPolicy{Mode: "all", ExternalMode: "all"}})
	if err != nil {
		t.Fatal(err)
	}
	n, err := f.store.CreateNode(model.Node{Name: "managed", Host: "managed.example", Enabled: true})
	if err != nil {
		t.Fatal(err)
	}
	entry, err := f.store.CreateInbound(model.Inbound{Name: "managed", Enabled: true, NodeID: n.ID, KernelType: "xray", Protocol: "vmess", Port: 443, ConfigJSON: "{}"})
	if err != nil {
		t.Fatal(err)
	}
	ext, err := f.store.CreateExternalNode(model.ExternalNode{Name: "external", Host: "external.example", Port: 443, Enabled: true, Protocol: "trojan", ConfigJSON: `{"password":"example"}`})
	if err != nil {
		t.Fatal(err)
	}
	_, err = f.store.CreateRelay(model.Relay{Name: "chain", Mode: "client_chain", ExitType: "external", Enabled: true, EntryInboundID: entry.ID, ExitExternalID: &ext.ID})
	if err != nil {
		t.Fatal(err)
	}
	var portal struct {
		Endpoints []struct {
			Name   string
			Online json.RawMessage
		}
	}
	// Regular users must never see external or external-chain endpoints by default.
	f.request("GET", "/api/public/sub/"+regular.SubToken, "", http.StatusOK, &portal)
	if len(portal.Endpoints) != 1 || portal.Endpoints[0].Name != "managed" {
		t.Fatalf("regular user leaked external endpoints: %+v", portal.Endpoints)
	}
	portal.Endpoints = nil
	f.request("GET", "/api/public/sub/"+user.SubToken, "", http.StatusOK, &portal)
	want := map[string]string{"managed": "false", "external": "null", "chain": "null"}
	for _, ep := range portal.Endpoints {
		if string(ep.Online) != want[ep.Name] {
			t.Fatalf("online for %s = %s", ep.Name, ep.Online)
		}
		delete(want, ep.Name)
	}
	if len(want) != 0 {
		t.Fatalf("missing endpoints: %v", want)
	}
}

func TestResidentialSubscriptionPortalAndDownloads(t *testing.T) {
	f := setup(t)
	user, err := f.store.CreateUser(model.User{Username: "subscriber", Enabled: true})
	if err != nil {
		t.Fatal(err)
	}
	const hop = "香港IEPL"
	for _, n := range []model.Node{
		{Name: hop, Host: "192.0.2.1", NodeRole: "relay"},
		{Name: "home", Host: "203.0.113.8", NodeRole: "residential", AccessMode: "byo_relay", Routing: &model.NodeRouting{BlockCNInbound: true}},
		{Name: "hidden", Host: "203.0.113.9", NodeRole: "residential", AccessMode: "managed_relay_only"},
	} {
		n.Enabled = true
		n, err = f.store.CreateNode(n)
		if err != nil {
			t.Fatal(err)
		}
		_, err = f.store.CreateInbound(model.Inbound{Enabled: true, Name: n.Name, NodeID: n.ID, KernelType: "xray", Protocol: "vmess", Port: 443, ConfigJSON: "{}"})
		if err != nil {
			t.Fatal(err)
		}
	}
	path := "/api/public/sub/" + user.SubToken
	type endpoint struct {
		Name           string
		NodeRole       string `json:"node_role"`
		AccessMode     string `json:"access_mode"`
		RelayRequired  bool   `json:"relay_required"`
		BlockCNInbound bool   `json:"block_cn_inbound"`
		DialerProxy    string `json:"dialer_proxy"`
		URI            string
		Snippets       map[string]string
	}
	var portal struct {
		SubURL    string `json:"sub_url"`
		URLs      map[string]string
		Endpoints []endpoint
	}
	f.request("GET", path+"?relay="+url.QueryEscape(" "+hop+" "), "", 200, &portal)
	if portal.SubURL != portal.URLs["auto"] || len(portal.URLs) != 8 || len(portal.Endpoints) != 2 {
		t.Fatalf("incorrect portal links or endpoint count: %v, %d", portal.URLs, len(portal.Endpoints))
	}
	for format, raw := range portal.URLs {
		link, err := url.Parse(raw)
		if err != nil || link.Path != "/sub/"+user.SubToken || link.Query().Get("relay") != hop ||
			(format == "auto" && link.Query().Has("format")) || (format != "auto" && link.Query().Get("format") != format) {
			t.Fatalf("unexpected %s link: %s", format, raw)
		}
	}
	seenHome := false
	for _, ep := range portal.Endpoints {
		switch ep.Name {
		case hop:
			if ep.DialerProxy != "" || ep.RelayRequired {
				t.Fatalf("entry unexpectedly chained: %v", ep)
			}
		case "home":
			seenHome = true
			if ep.DialerProxy != hop || !ep.RelayRequired || !ep.BlockCNInbound || ep.NodeRole != "residential" || ep.AccessMode != "byo_relay" || !strings.HasPrefix(ep.URI, "vmess://") {
				t.Fatalf("invalid residential metadata: %+v", ep)
			}
			for _, format := range []string{"mihomo", "egern", "surge", "loon", "singbox"} {
				if !strings.Contains(ep.Snippets[format], hop) {
					t.Errorf("missing configured hop in %s snippet: %q", format, ep.Snippets[format])
				}
			}
		default:
			t.Fatalf("unexpected bare endpoint %s", ep.Name)
		}
	}
	if !seenHome {
		t.Fatal("missing residential exit")
	}
	for _, tc := range []struct{ ua, typ, suffix, marker string }{
		{"Egern", "application/yaml", ".yaml", "prev_hop"},
		{"Surge", "text/plain", ".conf", "underlying-proxy"},
		{"Loon", "text/plain", ".conf", "[Proxy Chain]"},
		{"FlClash", "application/yaml", ".yaml", "dialer-proxy"},
		{"Hiddify", "application/json", ".json", `"detour"`},
		{"Shadowrocket", "text/plain", ".txt", "vmess://"},
	} {
		t.Run(tc.ua, func(t *testing.T) {
			req, err := http.NewRequest("GET", portal.SubURL, nil)
			if err != nil {
				t.Fatal(err)
			}
			req.Header.Set("User-Agent", tc.ua)
			res, err := f.client.Do(req)
			if err != nil {
				t.Fatal(err)
			}
			defer res.Body.Close()
			_, disposition, err := mime.ParseMediaType(res.Header.Get("Content-Disposition"))
			if err != nil || !strings.HasSuffix(disposition["filename"], tc.suffix) || !strings.HasPrefix(res.Header.Get("Content-Type"), tc.typ) {
				t.Fatalf("unexpected download headers: %v", res.Header)
			}
			body, err := io.ReadAll(res.Body)
			if err != nil {
				t.Fatal(err)
			}
			if tc.ua == "Shadowrocket" {
				body, err = base64.StdEncoding.DecodeString(string(body))
				if err != nil || strings.Count(string(body), "vmess://") != 2 {
					t.Fatalf("expected both manually chainable URIs")
				}
			}
			if res.StatusCode != 200 || !strings.Contains(string(body), tc.marker) || strings.Contains(string(body), "203.0.113.9") {
				t.Fatalf("unexpected %s download: %s", tc.ua, body)
			}
		})
	}
	f.request("GET", path, "", 200, &portal)
	for _, ep := range portal.Endpoints {
		if ep.RelayRequired && (ep.DialerProxy != "" || !strings.Contains(ep.Snippets["mihomo"], "<你的前置中转名称>")) {
			t.Fatal("expected a named placeholder for unbound residential snippets")
		}
	}
	for _, q := range []string{"relay=%0Afoo", "relay=foo%0D", "relay=x%00", "relay=%FF", "relay=" + strings.Repeat("a", 129), "relay=a&relay=b"} {
		for _, base := range []string{path, "/sub/" + user.SubToken} {
			f.request("GET", base+"?"+q, "", 400, nil)
		}
	}
}

func TestDashboardRecentPulls(t *testing.T) {
	f := setup(t)
	f.login("first-password", 200)
	var empty map[string]json.RawMessage
	f.request("GET", "/api/dashboard", "", 200, &empty)
	if string(empty["recent_pulls"]) != "[]" {
		t.Fatalf("empty recent_pulls = %s", empty["recent_pulls"])
	}
	var users []model.User
	for _, name := range []string{"alice", "bob"} {
		u, err := f.store.CreateUser(model.User{Username: name, Enabled: true})
		if err != nil {
			t.Fatal(err)
		}
		users = append(users, u)
	}
	for i := 0; i < 10; i++ {
		u := users[i%2]
		entry := model.SubPullLog{UserID: u.ID, ClientIP: fmt.Sprintf("192.0.2.%d", i), UserAgent: "Loon", Format: "loon", EndpointCount: i, PulledAt: int64(100 + i%3)}
		if err := f.store.RecordSubPull(entry, u.SubToken); err != nil {
			t.Fatal(err)
		}
	}
	var dashboard model.DashboardSummary
	f.request("GET", "/api/dashboard", "", 200, &dashboard)
	want := []int{8, 5, 2, 7, 4, 1, 9, 6}
	if len(dashboard.RecentPulls) != len(want) {
		t.Fatalf("got %d recent pulls", len(dashboard.RecentPulls))
	}
	for j, i := range want {
		p := dashboard.RecentPulls[j]
		u := users[i%2]
		if p.ID != int64(i+1) || p.UserID != u.ID || p.Username != u.Username || p.EndpointCount != i || p.PulledAt != int64(100+i%3) || p.UserAgent != "Loon" || p.Format != "loon" || p.ClientIP != fmt.Sprintf("192.0.2.%d", i) {
			t.Errorf("unexpected pull at %d: %+v", j, p)
		}
	}
}
