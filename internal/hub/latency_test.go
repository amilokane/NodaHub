package hub_test

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"reflect"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"github.com/orbishub/orbishub/internal/agent"
	"github.com/orbishub/orbishub/internal/config"
	"github.com/orbishub/orbishub/internal/db"
	"github.com/orbishub/orbishub/internal/hub"
	"github.com/orbishub/orbishub/internal/model"
	p "github.com/orbishub/orbishub/internal/protocol"
)

func TestLatencyMigrationFromV1(t *testing.T) {
	path := filepath.Join(t.TempDir(), "v1.db")
	legacy, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	// Phase one kept nodes and settings, with empty placeholders for future features.
	_, err = legacy.Exec(`CREATE TABLE schema_migrations(version INTEGER PRIMARY KEY);
		INSERT INTO schema_migrations VALUES(1);
		CREATE TABLE nodes(id INTEGER PRIMARY KEY AUTOINCREMENT,token TEXT NOT NULL UNIQUE,config TEXT NOT NULL,
			os TEXT NOT NULL DEFAULT '',arch TEXT NOT NULL DEFAULT '',agent_version TEXT NOT NULL DEFAULT '',
			last_seen_at DATETIME,created_at DATETIME NOT NULL,updated_at DATETIME NOT NULL);
		INSERT INTO nodes(id,token,config,created_at,updated_at)
			VALUES(17,'legacy-token','{"name":"legacy","enabled":true}',CURRENT_TIMESTAMP,CURRENT_TIMESTAMP);
		CREATE TABLE settings(key TEXT PRIMARY KEY,value TEXT NOT NULL);
		INSERT INTO settings VALUES('sub_path','legacy-sub');
		CREATE TABLE traffic_hourly(id INTEGER);
		CREATE TABLE inbounds(id INTEGER);
		CREATE TABLE certificates(id INTEGER);
		CREATE TABLE users(id INTEGER);
		CREATE TABLE sub_templates(id INTEGER);`)
	if closeErr := legacy.Close(); closeErr != nil || err != nil {
		t.Fatalf("create v1 fixture: %v, close: %v", err, closeErr)
	}
	store, err := db.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	var schemaVersion int
	var hasIndex bool
	err = store.DB.QueryRow(`SELECT (SELECT max(version) FROM schema_migrations),
		EXISTS(SELECT 1 FROM sqlite_master WHERE type='index' AND name='idx_latency_node_time')`).Scan(&schemaVersion, &hasIndex)
	if err != nil || schemaVersion != db.SchemaVersion || !hasIndex {
		t.Fatalf("migrated from v1 to v%d, latency index=%v, err=%v", schemaVersion, hasIndex, err)
	}
	n, err := store.GetByToken("legacy-token")
	if err != nil || n.ID != 17 || n.Name != "legacy" || !n.Enabled || n.LatencyTargets != nil {
		t.Fatalf("migrated node: %+v, %v", n, err)
	}
	settings, err := store.GetAll()
	if err != nil || settings.SubPath != "legacy-sub" || len(settings.LatencyTargets) != 0 {
		t.Fatal(settings, err)
	}
	// Two batches can finish in the same Unix second with different target selections.
	for _, names := range [][]string{{"a", "b"}, {"c"}} {
		res := model.NodeLatency{UpdatedAt: 101}
		for _, name := range names {
			res.Points = append(res.Points, model.LatencyPointResult{Name: name, OK: true, LatencyMs: 14})
		}
		if err := store.InsertLatencySamples(n.ID, res); err != nil {
			t.Fatal(err)
		}
	}
	samples, err := store.QueryLatencyHistory(n.ID, 101)
	if err != nil || len(samples) != 3 {
		t.Fatalf("expected three historical samples, got %v, %v", samples, err)
	}
	latest, err := store.LatestLatencyByNode()
	snapshot := latest[n.ID]
	if err != nil || snapshot.UpdatedAt != 101 || len(snapshot.Points) != 1 || snapshot.Points[0].Name != "c" {
		t.Fatalf("latest batch: %+v, %v", snapshot, err)
	}
	if err := store.DeleteNode(n.ID); err != nil {
		t.Fatal(err)
	}
	if samples, err := store.QueryLatencyHistory(n.ID, 0); err != nil || len(samples) != 0 {
		t.Fatalf("history after node removal: %v, %v", samples, err)
	}
}

func TestLatencyTargetSettings(t *testing.T) {
	f := setup(t)
	f.login("first-password", 200)
	requestBody := func(targets []model.LatencyTarget) string {
		t.Helper()
		b, err := json.Marshal(map[string]any{"latency_targets": targets})
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	pool := []model.LatencyTarget{
		{Name: strings.Repeat("粤", 20), Host: "edge.example.org", Port: 443, Enabled: true},
		{Name: "IPv6", Host: "2001:db8::9", Port: 65535},
	}
	// The limit counts Unicode characters. Thirty distinct points are allowed.
	for len(pool) < 30 {
		pool = append(pool, model.LatencyTarget{Name: fmt.Sprint(len(pool)), Host: "192.0.2.8", Port: 1})
	}
	var saved model.SystemSettings
	f.request("PUT", "/api/settings", requestBody(pool), 200, &saved)
	f.request("PUT", "/api/settings", `{"default_theme":"dark"}`, 200, &saved)
	if saved.DefaultTheme != "dark" || !slices.Equal(saved.LatencyTargets, pool) {
		t.Fatalf("targets lost in partial settings update: %+v", saved)
	}
	var raw string
	var stored []model.LatencyTarget
	if err := f.store.DB.QueryRow(`SELECT value FROM settings WHERE key='latency_targets'`).Scan(&raw); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal([]byte(raw), &stored); err != nil || !slices.Equal(stored, pool) {
		t.Fatalf("stored targets: %s, %v", raw, err)
	}
	for _, host := range []string{"", " localhost", "localHost.", "127.0.0.9", "::1", "::ffff:127.0.0.1",
		"0.0.0.0", "::", "foo..bar", "foo:443", "-bad.example", "bad\nhost", "bad host", "http://edge.example"} {
		target := model.LatencyTarget{Name: "test", Host: host, Port: 80}
		f.request("PUT", "/api/settings", requestBody([]model.LatencyTarget{target}), 400, nil)
	}
	for _, invalid := range [][]model.LatencyTarget{
		{{Name: "", Host: "edge.example", Port: 80}},
		{{Name: strings.Repeat("粤", 21), Host: "edge.example", Port: 80}},
		{{Name: "port", Host: "edge.example", Port: 0}},
		{{Name: "port", Host: "edge.example", Port: 65536}},
		{pool[0], pool[0]},
		append(slices.Clone(pool), model.LatencyTarget{Name: "extra", Host: "edge.example", Port: 80}),
	} {
		f.request("PUT", "/api/settings", requestBody(invalid), 400, nil)
	}
	f.request("GET", "/api/settings", "", 200, &saved)
	if !slices.Equal(saved.LatencyTargets, pool) {
		t.Fatalf("invalid request changed stored targets: %+v", saved.LatencyTargets)
	}
	f.request("PUT", "/api/settings", `{"latency_targets":[]}`, 200, &saved)
	if saved.LatencyTargets == nil || len(saved.LatencyTargets) != 0 {
		t.Fatalf("empty targets: %#v", saved.LatencyTargets)
	}
}

func waitForLatency(t *testing.T, description string, check func() bool) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for !check() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", description)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func TestLatencyProbeThroughAgent(t *testing.T) {
	f := setup(t)
	var n model.Node
	for _, route := range []struct{ method, path string }{
		{"POST", "/api/nodes/1/probe"}, {"PUT", "/api/nodes/1/latency-targets"}, {"GET", "/api/nodes/1/latency/history?range=24h"},
	} {
		f.request(route.method, route.path, "", 401, nil)
	}
	f.login("first-password", 200)
	f.request("POST", "/api/nodes", `{"name":"agent"}`, 201, &n)
	path := fmt.Sprintf("/api/nodes/%d", n.ID)

	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { listener.Close() })
	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			conn.Close()
		}
	}()
	// Write the fixture directly to this disposable DB so the Agent only dials our listener.
	settings, err := f.store.GetAll()
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"default", "optional"} {
		settings.LatencyTargets = append(settings.LatencyTargets, model.LatencyTarget{
			Name: name, Host: "127.0.0.1", Port: listener.Addr().(*net.TCPAddr).Port, Enabled: name == "default",
		})
	}
	if err := f.store.SetManyWithProbeChanges(settings, nil); err != nil {
		t.Fatal(err)
	}
	if response := f.request("POST", path+"/probe", "", 502, nil); !strings.Contains(strings.ToLower(response), "offline") {
		t.Fatal(response)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	client := agent.Client{
		Config: config.AgentConfig{
			HubURL: f.url, NodeToken: n.Token, DataDir: t.TempDir(), HeartbeatInterval: 40 * time.Millisecond,
		},
		AllowLocalProbe: true,
	}
	go func() { done <- client.Run(ctx) }()
	t.Cleanup(func() {
		cancel()
		select {
		case err := <-done:
			if err != nil {
				t.Error(err)
			}
		case <-time.After(3 * time.Second):
			t.Error("Agent did not stop")
		}
	})

	get := func() model.Node {
		t.Helper()
		var nodes []model.Node
		f.request("GET", "/api/nodes", "", 200, &nodes)
		if len(nodes) != 1 || nodes[0].ID != n.ID {
			t.Fatalf("unexpected node list: %+v", nodes)
		}
		return nodes[0]
	}
	waitForLatency(t, "hello probe and disk heartbeat", func() bool {
		node := get()
		// Some GOOS targets legitimately return zero from the fallback disk sampler.
		if runtime.GOOS == "windows" || runtime.GOOS == "linux" || runtime.GOOS == "darwin" {
			if node.DiskTotal == 0 || node.DiskUsed == 0 {
				return false
			}
		}
		return node.Online && node.DiskUsed <= node.DiskTotal &&
			node.Latency != nil && len(node.Latency.Points) == 1 && node.Latency.Points[0].Name == "default" && node.Latency.Points[0].OK
	})
	// The scheduler runs one inspection immediately before its five-minute ticker.
	func() {
		stop := f.s.StartScheduler(ctx)
		defer stop()
		waitForLatency(t, "scheduled probe", func() bool {
			samples, err := f.store.QueryLatencyHistory(n.ID, 0)
			if err != nil {
				t.Fatal(err)
			}
			return len(samples) >= 2
		})
	}()
	selectPoints := func(body string) model.Node {
		t.Helper()
		var updated model.Node
		f.request("PUT", path+"/latency-targets", body, 200, &updated)
		if updated.ID != n.ID || updated.Name != n.Name || updated.Token != n.Token || !updated.Online {
			t.Fatalf("incomplete updated node: %+v", updated)
		}
		return updated
	}
	updated := selectPoints(`{"custom":true,"points":["optional","default"]}`)
	if updated.LatencyTargets == nil || len(updated.LatencyTargets.Points) != 2 {
		t.Fatal(updated.LatencyTargets)
	}
	waitForLatency(t, "probe after selecting the disabled point", func() bool {
		snapshot := get().Latency
		return snapshot != nil && len(snapshot.Points) == 2 && snapshot.Points[1].Name == "optional"
	})
	var res model.NodeLatency
	f.request("POST", path+"/probe", "", 200, &res)
	if res.UpdatedAt == 0 || len(res.Points) != 2 {
		t.Fatalf("manual probe: %+v", res)
	}
	for i, p := range res.Points {
		if p.Name != settings.LatencyTargets[i].Name || !p.OK || p.LossPct != 0 || p.LatencyMs < 0 || p.Error != "" {
			t.Fatalf("unexpected TCP result at index %d: %+v", i, p)
		}
	}
	memory := get()
	if !reflect.DeepEqual(memory.Latency, &res) {
		t.Fatalf("node list snapshot %+v, acknowledgment %+v", memory.Latency, res)
	}
	var history struct {
		Series []struct {
			Name   string
			Points []struct {
				TS int64
				OK bool
			}
		}
	}
	f.request("GET", path+"/latency/history?range=24h", "", 200, &history)
	if len(history.Series) != 2 {
		t.Fatalf("probe history: %+v", history.Series)
	}
	for _, series := range history.Series {
		if len(series.Points) < 2 || series.Points[len(series.Points)-1].TS != res.UpdatedAt || !series.Points[len(series.Points)-1].OK {
			t.Fatalf("missing manual probe in history: %+v", series)
		}
	}

	restarted := hub.NewServer(config.HubConfig{JWTSecret: "test-key"}, f.store, nil)
	restartedHTTP := httptest.NewServer(restarted)
	defer restartedHTTP.Close()
	afterRestart := fixture{t: t, url: restartedHTTP.URL, client: restartedHTTP.Client(), token: f.token}
	var restored model.Node
	afterRestart.request("GET", path, "", 200, &restored)
	if restored.Online || !reflect.DeepEqual(restored.Latency, &res) || restored.LatencyTargets == nil {
		t.Fatalf("restored node snapshot: %+v", restored)
	}

	updated = selectPoints(`{"custom":true,"points":[]}`)
	if updated.LatencyTargets == nil || updated.LatencyTargets.Points == nil || len(updated.LatencyTargets.Points) != 0 {
		t.Fatal(updated.LatencyTargets)
	}
	waitForLatency(t, "empty selection to clear snapshot", func() bool { return get().Latency == nil })
	var empty model.NodeLatency
	f.request("POST", path+"/probe", "", 200, &empty)
	if empty.Points == nil || len(empty.Points) != 0 {
		t.Fatalf("empty probe: %+v", empty)
	}
	updated = selectPoints(`{"custom":false,"points":[]}`)
	if updated.LatencyTargets != nil {
		t.Fatal(updated.LatencyTargets)
	}
	waitForLatency(t, "restored default selection", func() bool {
		snapshot := get().Latency
		return snapshot != nil && len(snapshot.Points) == 1 && snapshot.Points[0].Name == "default"
	})
}

func TestInFlightProbeAfterDisablingTargets(t *testing.T) {
	f := setup(t)
	f.login("first-password", 200)
	var node model.Node
	f.request("POST", "/api/nodes", `{"name":"edge"}`, 201, &node)
	f.request("PUT", "/api/settings", `{"latency_targets":[{"name":"old","host":"edge.example","port":80,"enabled":true}]}`, 200, nil)
	path := fmt.Sprintf("/api/nodes/%d", node.ID)
	url := "ws" + strings.TrimPrefix(f.url, "http") + "/ws/agent"
	conn, _, err := websocket.DefaultDialer.Dial(url, http.Header{"Authorization": {"Bearer " + node.Token}})
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()

	// The manual probe controls the timing. Hold its ACK until the PUT has completed.
	waitForLatency(t, "WebSocket registration", func() bool {
		var current model.Node
		f.request("GET", path, "", 200, &current)
		return current.Online
	})
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	done := make(chan error, 1)
	go func() {
		_, err := f.s.ProbeNode(ctx, node.ID)
		done <- err
	}()
	conn.SetReadDeadline(time.Now().Add(5 * time.Second))
	var command p.Envelope
	if err := conn.ReadJSON(&command); err != nil || command.Type != p.ProbeLatency {
		t.Fatalf("expected latency command, got %v, %v", command, err)
	}
	f.request("PUT", path+"/latency-targets", `{"custom":true,"points":[]}`, 200, nil)
	ack, err := p.NewEnvelope(p.ProbeLatencyAck, command.RequestID, p.ProbeLatencyAckPayload{
		CommandAckPayload: p.CommandAckPayload{OK: true},
		UpdatedAt:         time.Now().Unix(),
		Points:            []model.LatencyPointResult{{Name: "old", OK: true, LatencyMs: 3}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := conn.WriteJSON(ack); err != nil {
		t.Fatal(err)
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	var current model.Node
	f.request("GET", path, "", 200, &current)
	latest, err := f.store.LatestLatencyByNode()
	if _, persisted := latest[node.ID]; err != nil || persisted || current.Latency != nil {
		t.Fatalf("disabled probe restored a snapshot: %+v, %+v, %v", current.Latency, latest, err)
	}
}

func TestLatencyEndpointChangesWhileOffline(t *testing.T) {
	f := setup(t)
	f.login("first-password", 200)
	var node model.Node
	f.request("POST", "/api/nodes", `{"name":"edge"}`, 201, &node)
	path := fmt.Sprintf("/api/nodes/%d", node.ID)
	configure := func(host string, port int) {
		t.Helper()
		f.request("PUT", "/api/settings", fmt.Sprintf(`{"latency_targets":[
			{"name":"same","host":%q,"port":%d,"enabled":true},
			{"name":"stable","host":"192.0.2.1","port":80,"enabled":true}]}`, host, port), 200, nil)
	}
	oldAgent := func() {
		t.Helper()
		connectReplyingAgent(t, f, node, false, func(p.TraceRoutePayload) p.TraceRouteAckPayload {
			t.Error("unexpected traceroute")
			return p.TraceRouteAckPayload{}
		})
	}
	configure("edge.example", 443)
	f.request("PUT", path+"/latency-targets", `{"custom":true,"points":["same","stable"]}`, 200, nil)
	seen := map[string]bool{}
	for _, target := range []struct {
		host, endpoint string
		port           int
	}{
		{"edge.example", "edge.example:443", 443},
		{"edge.example", "edge.example:8443", 8443},
		{"2001:db8::1", "[2001:db8::1]:8443", 8443},
	} {
		configure(target.host, target.port)
		if len(seen) != 0 {
			var offline model.Node
			f.request("GET", path, "", 200, &offline)
			if offline.Online || offline.Latency == nil || len(offline.Latency.Points) != 1 || offline.Latency.Points[0].Name != "stable" {
				t.Fatalf("stale or missing offline RTTs: %+v", offline.Latency)
			}
			saved, err := f.store.LatestLatencyByNode()
			if err != nil || !reflect.DeepEqual(*offline.Latency, saved[node.ID]) {
				t.Fatalf("persisted RTTs %+v, err=%v", saved, err)
			}
		}
		oldAgent()
		var snapshot model.NodeLatency
		f.request("POST", path+"/probe", "", 200, &snapshot)
		if len(snapshot.Points) != 2 || snapshot.Points[0].Endpoint != target.endpoint {
			t.Fatalf("endpoint on a legacy ACK: %+v", snapshot)
		}
		seen[target.endpoint] = true
		f.s.WS.Disconnect(node.ID)
	}
	f.request("PUT", path+"/latency-targets", `{"custom":true,"points":["stable"]}`, 200, &node)
	if node.Latency == nil || len(node.Latency.Points) != 1 || node.Latency.Points[0].Name != "stable" {
		t.Fatalf("node selection kept a disabled sample: %+v", node.Latency)
	}
	var history struct {
		Series []struct {
			Name, Endpoint string
			Points         []json.RawMessage
		}
	}
	f.request("GET", path+"/latency/history", "", 200, &history)
	for _, line := range history.Series {
		if line.Name == "stable" {
			continue
		}
		if !seen[line.Endpoint] || len(line.Points) == 0 {
			t.Fatalf("unexpected historical line: %+v", line)
		}
		delete(seen, line.Endpoint)
	}
	if len(history.Series) != 4 || len(seen) != 0 {
		t.Fatalf("missing endpoint histories %v, series=%+v", seen, history.Series)
	}
}

func TestLatencyHistoryRangesAndRetention(t *testing.T) {
	f := setup(t)
	f.login("first-password", 200)
	var node, other model.Node
	f.request("POST", "/api/nodes", `{"name":"monitored"}`, 201, &node)
	f.request("POST", "/api/nodes", `{"name":"other"}`, 201, &other)
	path := fmt.Sprintf("/api/nodes/%d/latency/history?range=", node.ID)
	type point struct {
		TS        int64   `json:"ts"`
		OK        bool    `json:"ok"`
		LatencyMs int64   `json:"latency_ms"`
		LossPct   float64 `json:"loss_pct"`
	}
	read := func(period string) map[string][]point {
		t.Helper()
		var history struct {
			NodeID int64  `json:"node_id"`
			Range  string `json:"range"`
			Series []struct {
				Name   string  `json:"name"`
				Points []point `json:"points"`
			} `json:"series"`
		}
		f.request("GET", path+period, "", 200, &history)
		if history.NodeID != node.ID || history.Range != period || history.Series == nil {
			t.Fatalf("unexpected history envelope: %+v", history)
		}
		series := make(map[string][]point)
		for _, row := range history.Series {
			if _, found := series[row.Name]; found || len(row.Points) == 0 {
				t.Fatalf("unexpected history series: %+v", row)
			}
			series[row.Name] = row.Points
		}
		return series
	}
	if empty := read("24h"); len(empty) != 0 {
		t.Fatal(empty)
	}
	f.request("GET", path+"30d", "", 400, nil)
	now := time.Now().UTC()
	ancient, older, latest := now.Add(-8*24*time.Hour).Unix(), now.Add(-36*time.Hour).Unix(), now.Add(-time.Hour).Unix()
	add := func(nodeID, ts int64, name string, ok bool, ms int64, loss float64) {
		t.Helper()
		err := f.store.InsertLatencySamples(nodeID, model.NodeLatency{
			UpdatedAt: ts, Points: []model.LatencyPointResult{{Name: name, OK: ok, LatencyMs: ms, LossPct: loss}},
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	add(node.ID, ancient, "expired", true, 4, 0)
	weekOnly := now.Add(-73 * time.Hour).Unix()
	add(node.ID, weekOnly, "a", true, 40, 50)
	add(node.ID, older, "a", true, 30, 25)
	add(node.ID, latest, "a", false, 0, 100)
	add(node.ID, latest+1, "b", true, 10, 0)
	add(other.ID, latest, "other node", true, 20, 0)
	expected := map[string][]point{"a": {{latest, false, 0, 100}}, "b": {{latest + 1, true, 10, 0}}}
	if rows := read("24h"); !reflect.DeepEqual(rows, expected) {
		t.Fatalf("24h series: %+v", rows)
	}
	expected["a"] = append([]point{{older, true, 30, 25}}, expected["a"]...)
	if rows := read("3d"); !reflect.DeepEqual(rows, expected) {
		t.Fatalf("3d series: %+v", rows)
	}
	expected["a"] = append([]point{{weekOnly, true, 40, 50}}, expected["a"]...)
	if rows := read("7d"); !reflect.DeepEqual(rows, expected) {
		t.Fatalf("7d series: %+v", rows)
	}
	// Traffic retention may be disabled independently of the seven-day latency retention.
	f.request("PUT", "/api/settings", `{"traffic_retention_days":0}`, 200, nil)
	stop := f.s.StartScheduler(context.Background())
	defer stop()
	waitForLatency(t, "daily history cleanup", func() bool {
		var count int
		if err := f.store.DB.QueryRow(`SELECT COUNT(*) FROM node_latency_history WHERE node_id=?`, node.ID).Scan(&count); err != nil {
			t.Fatal(err)
		}
		return count == 4
	})
	if rows := read("7d"); !reflect.DeepEqual(rows, expected) {
		t.Fatalf("recent history changed after cleanup: %+v", rows)
	}
}
