package agent

import (
	"context"
	"github.com/gorilla/websocket"
	p "github.com/nodahub/nodahub/internal/protocol"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestClashStreamAndKick(t *testing.T) {
	frames := make(chan string, 4)
	deleted := make(chan string, 1)
	ctx, cancel := context.WithCancel(t.Context())
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer secret" {
			http.Error(w, "auth", 401)
			return
		}
		if r.Method == "DELETE" {
			deleted <- r.URL.Path
			return
		}
		if r.URL.Query().Get("token") != "secret" || r.URL.Query().Get("interval") != "1000" {
			http.Error(w, "query", 400)
			return
		}
		up := websocket.Upgrader{}
		ws, e := up.Upgrade(w, r, nil)
		if e != nil {
			return
		}
		defer ws.Close()
		for {
			select {
			case <-ctx.Done():
				return
			case frame := <-frames:
				if ws.WriteMessage(websocket.TextMessage, []byte(frame)) != nil {
					return
				}
			}
		}
	}))
	defer srv.Close()
	addr := strings.TrimPrefix(srv.URL, "http://")
	c := TrafficCollector{addr: addr, secret: "secret"}
	done := make(chan struct{})
	go func() { defer close(done); c.clash(ctx, addr, "secret") }()
	defer func() { cancel(); <-done }()
	sample := func(frame string, want count) {
		t.Helper()
		frames <- frame
		until := time.Now().Add(2 * time.Second)
		for time.Now().Before(until) {
			c.mu.Lock()
			ok := c.total == want
			c.mu.Unlock()
			if ok {
				return
			}
			time.Sleep(time.Millisecond)
		}
		t.Fatal("missing frame")
	}
	sample(`{"uploadTotal":4,"connections":[{"id":"abc","upload":4,"metadata":{"inboundUser":"alice","inbound":"in-2"}}]}`, count{4, 0})
	if e := c.KickUser(ctx, p.KickUserPayload{Identifiers: []string{"alice"}}); e != nil {
		t.Fatal(e)
	}
	select {
	case path := <-deleted:
		if path != "/connections/abc" {
			t.Fatal(path)
		}
	default:
		t.Fatal("not kicked")
	}
	sample(`{"uploadTotal":8,"connections":[{"id":"abc","upload":8,"metadata":{"inboundUser":"alice","inbound":"in-2"}}]}`, count{8, 0})
	sample(`{"uploadTotal":10,"connections":[]}`, count{10, 0})
	sample(`{"uploadTotal":1,"connections":[]}`, count{1, 0})
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.pending[key{"in-2", "alice"}].Upload != 4 || c.pending[key{}].Upload != 3 || len(c.prev) != 0 {
		t.Fatal(c.pending)
	}
}
func TestXrayStats(t *testing.T) {
	v, e := parseXray([]byte(`{"stat":[{"name":"user>>>alice>>>traffic>>>uplink","value":"42"},{"name":"inbound>>>in-1>>>traffic>>>uplink","value":50},{"name":"inbound>>>api-in>>>traffic>>>downlink","value":90}]}`))
	if e != nil || v[key{user: "alice"}] != (count{42, 0}) || v[key{}] != (count{8, 0}) {
		t.Fatal(v, e)
	}
}
