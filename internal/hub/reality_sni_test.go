package hub

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"github.com/orbishub/orbishub/internal/config"
	"github.com/orbishub/orbishub/internal/db"
	"github.com/orbishub/orbishub/internal/kernel/spec"
	"github.com/orbishub/orbishub/internal/model"
	p "github.com/orbishub/orbishub/internal/protocol"
)

func TestCleanRealityDomainInputAndMainlandCheck(t *testing.T) {
	got, err := cleanRealityDomainInput(" https://WWW.Sony.JP:443/path?x=1 ")
	if err != nil || got != "www.sony.jp" {
		t.Fatalf("cleanRealityDomainInput = %q, %v", got, err)
	}
	for _, bad := range []string{"", "1.1.1.1", "localhost", "bad domain.com", "-foo.com"} {
		if _, err := cleanRealityDomainInput(bad); err == nil {
			t.Fatalf("expected error for %q", bad)
		}
	}
	isCN, err := spec.IsMainlandIP(netip.MustParseAddr("223.5.5.5"))
	if err != nil || !isCN {
		t.Fatalf("223.5.5.5 should be mainland China: isCN=%v err=%v", isCN, err)
	}
	isCN, err = spec.IsMainlandIP(netip.MustParseAddr("8.8.8.8"))
	if err != nil || isCN {
		t.Fatalf("8.8.8.8 should not be mainland China: isCN=%v err=%v", isCN, err)
	}
}

func setupRealityHub(t *testing.T) (*Server, *httptest.Server, string) {
	t.Helper()
	store, err := db.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { store.Close() })
	cfg := config.HubConfig{AdminUser: "admin", AdminPass: "test-password", JWTSecret: "test-secret"}
	if _, err := BootstrapAdmin(cfg, store); err != nil {
		t.Fatal(err)
	}
	srv := NewServer(cfg, store, nil)
	srv.loginLimiter = nil
	srv.wsLimiter = nil
	ts := httptest.NewServer(srv)
	t.Cleanup(func() {
		srv.WS.Close()
		ts.Close()
	})
	resp, err := ts.Client().Post(ts.URL+"/api/auth/login", "application/json", strings.NewReader(`{"username":"admin","password":"test-password"}`))
	if err != nil || resp.StatusCode != 200 {
		t.Fatalf("login failed: %v %v", resp, err)
	}
	var auth struct {
		Token string `json:"token"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&auth); err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	return srv, ts, auth.Token
}

func hubJSON(t *testing.T, ts *httptest.Server, token, method, path, body string, want int, out any) {
	t.Helper()
	req, err := http.NewRequest(method, ts.URL+path, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := ts.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != want {
		var buf bytes.Buffer
		buf.ReadFrom(resp.Body)
		t.Fatalf("%s %s status=%d want=%d body=%s", method, path, resp.StatusCode, want, buf.String())
	}
	if out != nil {
		if err := json.NewDecoder(resp.Body).Decode(out); err != nil {
			t.Fatal(err)
		}
	}
}

func connectRealityAgent(t *testing.T, ts *httptest.Server, node model.Node, supportsReality bool, responder func(p.ProbeRealitySNIPayload) p.ProbeRealitySNIAckPayload) {
	t.Helper()
	wsURL := "ws" + strings.TrimPrefix(ts.URL, "http") + "/ws/agent"
	conn, _, err := websocket.DefaultDialer.Dial(wsURL, http.Header{"Authorization": []string{"Bearer " + node.Token}})
	if err != nil {
		t.Fatal(err)
	}
	hello, _ := p.NewEnvelope(p.Hello, "", p.HelloPayload{
		SupportsRealityProbe: supportsReality,
		AgentVersion:         "1.0.14",
		OS:                   "linux",
		Arch:                 "amd64",
		Hostname:             "edge",
		Kernels:              map[string]p.KernelRuntimeInfo{},
	})
	if err := conn.WriteJSON(hello); err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		for {
			var env p.Envelope
			if err := conn.ReadJSON(&env); err != nil {
				return
			}
			switch env.Type {
			case p.ProbeRealitySNI:
				var req p.ProbeRealitySNIPayload
				_ = json.Unmarshal(env.Payload, &req)
				ack := responder(req)
				replyEnv, _ := p.NewEnvelope(p.ProbeRealitySNIAck, env.RequestID, ack)
				_ = conn.WriteJSON(replyEnv)
			case p.ProbeLatency:
				replyEnv, _ := p.NewEnvelope(p.ProbeLatencyAck, env.RequestID, p.ProbeLatencyAckPayload{CommandAckPayload: p.CommandAckPayload{OK: true}})
				_ = conn.WriteJSON(replyEnv)
			case p.Ping:
				replyEnv, _ := p.NewEnvelope(p.Pong, env.RequestID, p.PongPayload{})
				_ = conn.WriteJSON(replyEnv)
			}
		}
	}()
	t.Cleanup(func() {
		conn.Close()
		<-done
	})
}

func TestRealitySNIProbeAPI(t *testing.T) {
	srv, ts, token := setupRealityHub(t)

	hubJSON(t, ts, "", "POST", "/api/nodes/1/reality-sni/probe", `{}`, 401, nil)
	hubJSON(t, ts, token, "POST", "/api/nodes/999/reality-sni/probe", `{}`, 404, nil)

	var node model.Node
	hubJSON(t, ts, token, "POST", "/api/nodes", `{"name":"jp-node","host":"198.51.100.10"}`, 201, &node)
	probePath := fmt.Sprintf("/api/nodes/%d/reality-sni/probe", node.ID)

	hubJSON(t, ts, token, "POST", probePath, `{"region":"MARS"}`, 400, nil)

	// 1. Offline node -> graceful curated fallback
	var offlineResp realitySNIProbeResponse
	hubJSON(t, ts, token, "POST", probePath, `{"region":"JP"}`, 200, &offlineResp)
	if offlineResp.Probed || offlineResp.FallbackReason != "offline" || offlineResp.Region != "JP" || len(offlineResp.Candidates) == 0 {
		t.Fatalf("unexpected offline response: %+v", offlineResp)
	}

	// 2. Online old agent (supportsReality=false) -> agent_outdated fallback
	connectRealityAgent(t, ts, node, false, nil)
	deadline := time.Now().Add(2 * time.Second)
	for !srv.WS.online(node.ID) && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	var outdatedResp realitySNIProbeResponse
	hubJSON(t, ts, token, "POST", probePath, `{"region":"auto"}`, 200, &outdatedResp)
	if outdatedResp.Probed || outdatedResp.FallbackReason != "agent_outdated" || len(outdatedResp.Candidates) == 0 {
		t.Fatalf("unexpected outdated response: %+v", outdatedResp)
	}

	// 3. Reconnect with supportsReality=true -> live agent ranking
	connectRealityAgent(t, ts, node, true, func(req p.ProbeRealitySNIPayload) p.ProbeRealitySNIAckPayload {
		if !req.DetectCountry || !req.CheckHTTP {
			t.Errorf("expected DetectCountry and CheckHTTP, got %+v", req)
		}
		return p.ProbeRealitySNIAckPayload{
			CommandAckPayload: p.CommandAckPayload{OK: true},
			Country:           "JP",
			Region:            "JP",
			ProbedAt:          time.Now().Unix(),
			Results: []p.RealitySNIProbeResult{
				{Domain: "www.yahoo.co.jp", Group: "regional", OK: true, RTTMs: 30, TLSVersion: "TLSv1.3", ALPN: "h2", HTTPStatus: 200},
				{Domain: "www.sony.jp", Group: "regional", OK: true, RTTMs: 12, TLSVersion: "TLSv1.3", ALPN: "h2", HTTPStatus: 200},
				{Domain: "www.honda.co.jp", Group: "regional", OK: true, RTTMs: 5, TLSVersion: "TLSv1.3", ALPN: "h2", HTTPStatus: 200, IsCloudflare: true},
				{Domain: "www.gentoo.org", Group: "global", OK: true, RTTMs: 8, TLSVersion: "TLSv1.3", ALPN: "h2", HTTPStatus: 200},
				{Domain: "www.debian.org", Group: "global", OK: false, Error: "timeout"},
			},
		}
	})
	deadline = time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if on, sup := srv.WS.realityProbeSupport(node.ID); on && sup {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}

	var liveResp realitySNIProbeResponse
	hubJSON(t, ts, token, "POST", probePath, `{"region":"auto"}`, 200, &liveResp)
	if !liveResp.Probed || liveResp.Source != "agent" || liveResp.Country != "JP" || liveResp.Region != "JP" {
		t.Fatalf("unexpected liveResp metadata: %+v", liveResp)
	}
	// www.sony.jp (12ms clean regional) must rank before www.yahoo.co.jp (30ms clean regional),
	// before www.gentoo.org (8ms clean global), before www.honda.co.jp (5ms CF warn), before timeout.
	if liveResp.Recommended != "www.sony.jp" {
		t.Fatalf("recommended = %q, want www.sony.jp (candidates=%+v)", liveResp.Recommended, liveResp.Candidates)
	}
	gotOrder := make([]string, len(liveResp.Candidates))
	for i, c := range liveResp.Candidates {
		gotOrder[i] = c.Domain
	}
	wantOrder := []string{"www.sony.jp", "www.yahoo.co.jp", "www.gentoo.org", "www.honda.co.jp", "www.debian.org"}
	for i := range wantOrder {
		if gotOrder[i] != wantOrder[i] {
			t.Fatalf("order = %v, want %v", gotOrder, wantOrder)
		}
	}
}

func TestRealitySNIVerifyAPI(t *testing.T) {
	srv, ts, token := setupRealityHub(t)

	var node model.Node
	hubJSON(t, ts, token, "POST", "/api/nodes", `{"name":"us-node","host":"198.51.100.20"}`, 201, &node)
	verifyPath := fmt.Sprintf("/api/nodes/%d/reality-sni/verify", node.ID)

	connectRealityAgent(t, ts, node, true, func(req p.ProbeRealitySNIPayload) p.ProbeRealitySNIAckPayload {
		return p.ProbeRealitySNIAckPayload{
			CommandAckPayload: p.CommandAckPayload{OK: true},
			ProbedAt:          time.Now().Unix(),
			Results: []p.RealitySNIProbeResult{
				{
					Domain:     req.Domains[0],
					Group:      "custom",
					OK:         true,
					RTTMs:      19,
					TLSVersion: "TLSv1.3",
					ALPN:       "h2",
					HTTPStatus: 200,
					ResolvedIP: "93.184.216.34",
				},
			},
		}
	})
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if on, sup := srv.WS.realityProbeSupport(node.ID); on && sup {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}

	origBase := globalpingAPIBase
	origClient := globalpingClient
	origDelay := globalpingPollDelay
	t.Cleanup(func() {
		globalpingAPIBase = origBase
		globalpingClient = origClient
		globalpingPollDelay = origDelay
	})
	globalpingPollDelay = 5 * time.Millisecond

	var mode atomic.Int32 // 0=pass, 1=cn-cdn, 2=blocked, 3=rate-limit
	gpSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			if mode.Load() == 3 {
				w.WriteHeader(http.StatusTooManyRequests)
				return
			}
			w.Write([]byte(`{"id":"m1"}`))
			return
		}
		switch mode.Load() {
		case 0:
			w.Write([]byte(`{"status":"finished","results":[{"result":{"status":"finished","statusCode":200,"resolvedAddress":"93.184.216.34"}},{"result":{"status":"finished","statusCode":200,"resolvedAddress":"8.8.8.8"}}]}`))
		case 1:
			w.Write([]byte(`{"status":"finished","results":[{"result":{"status":"finished","statusCode":200,"resolvedAddress":"223.5.5.5"}}]}`))
		case 2:
			w.Write([]byte(`{"status":"finished","results":[{"result":{"status":"failed","statusCode":0,"resolvedAddress":"93.184.216.34"}},{"result":{"status":"failed","statusCode":0,"resolvedAddress":"93.184.216.34"}}]}`))
		}
	}))
	defer gpSrv.Close()
	globalpingAPIBase = gpSrv.URL
	globalpingClient = gpSrv.Client()

	// 1. All 4 checks pass
	mode.Store(0)
	var passResp realitySNIVerifyResponse
	hubJSON(t, ts, token, "POST", verifyPath, `{"domain":"https://www.sony.jp:443/"}`, 200, &passResp)
	if passResp.Overall != "pass" || passResp.Source != "agent" || passResp.Domain != "www.sony.jp" ||
		passResp.Checks.TLS13H2.Status != "pass" || passResp.Checks.NonCF.Status != "pass" ||
		passResp.Checks.NoCNCDN.Status != "pass" || passResp.Checks.CNReachable.Status != "pass" ||
		passResp.Checks.CNReachable.Reachable != 2 {
		t.Fatalf("unexpected passResp: %+v", passResp)
	}

	// 2. Mainland China CDN IP detected -> fail
	mode.Store(1)
	var cdnResp realitySNIVerifyResponse
	hubJSON(t, ts, token, "POST", verifyPath, `{"domain":"www.microsoft.com"}`, 200, &cdnResp)
	if cdnResp.Overall != "fail" || cdnResp.Checks.NoCNCDN.Status != "fail" || cdnResp.Checks.NoCNCDN.IP != "223.5.5.5" {
		t.Fatalf("expected CN CDN failure, got %+v", cdnResp)
	}

	// 3. Blocked in mainland China -> fail
	mode.Store(2)
	var blockedResp realitySNIVerifyResponse
	hubJSON(t, ts, token, "POST", verifyPath, `{"domain":"blocked.example.com"}`, 200, &blockedResp)
	if blockedResp.Overall != "fail" || blockedResp.Checks.CNReachable.Status != "fail" || blockedResp.Checks.CNReachable.Total != 2 {
		t.Fatalf("expected CN blocked failure, got %+v", blockedResp)
	}

	// 4. Globalping rate-limited -> graceful skip, overall stays pass
	mode.Store(3)
	var skippedResp realitySNIVerifyResponse
	hubJSON(t, ts, token, "POST", verifyPath, `{"domain":"www.gentoo.org"}`, 200, &skippedResp)
	if skippedResp.Overall != "pass" || skippedResp.Checks.NoCNCDN.Status != "skipped" || skippedResp.Checks.CNReachable.Status != "skipped" {
		t.Fatalf("expected graceful skip, got %+v", skippedResp)
	}
}
