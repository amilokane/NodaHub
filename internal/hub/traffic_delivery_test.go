package hub_test

import (
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/gorilla/websocket"
	"github.com/orbishub/orbishub/internal/model"
	p "github.com/orbishub/orbishub/internal/protocol"
)

func TestTrafficCommitReplayOverNewSession(t *testing.T) {
	f := setup(t)
	node, err := f.store.CreateNode(model.Node{Name: "meter", Enabled: true})
	if err != nil {
		t.Fatal(err)
	}
	dial := func() *websocket.Conn {
		t.Helper()
		c, _, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(f.url, "http")+"/ws/agent", http.Header{"Authorization": []string{"Bearer " + node.Token}})
		if err != nil {
			t.Fatal(err)
		}
		return c
	}
	b := p.TrafficBatchPayload{Stream: uuid.NewString(), Sequence: 1, Entries: []p.TrafficReportPayload{{Upload: 210}}}
	env, err := p.NewEnvelope(p.TrafficBatch, fmt.Sprintf("%s/%d", b.Stream, b.Sequence), b)
	if err != nil {
		t.Fatal(err)
	}
	first := dial()
	if err = first.WriteJSON(env); err != nil {
		t.Fatal(err)
	}
	// Drop the first ACK after its database transaction completed.
	deadline := time.Now().Add(3 * time.Second)
	for {
		n, err := f.store.GetNode(node.ID)
		if err != nil {
			t.Fatal(err)
		}
		if n.TrafficUsed == 210 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("Hub never committed first batch")
		}
		time.Sleep(5 * time.Millisecond)
	}
	first.Close()
	second := dial()
	defer second.Close()
	if err = second.WriteJSON(env); err != nil {
		t.Fatal(err)
	}
	second.SetReadDeadline(time.Now().Add(3 * time.Second))
	var ack p.Envelope
	if err = second.ReadJSON(&ack); err != nil || ack.Type != p.TrafficCommitted || ack.RequestID != env.RequestID {
		t.Fatal("replay ACK", ack.Type, err)
	}
	n, err := f.store.GetNode(node.ID)
	if err != nil || n.TrafficUsed != 210 {
		t.Fatal(n.TrafficUsed, err)
	}
}
