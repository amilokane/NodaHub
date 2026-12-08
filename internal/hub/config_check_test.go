package hub

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/orbishub/orbishub/internal/db"
)

func TestFailedConfigDiscoveryReleasesPeer(t *testing.T) {
	store, err := db.Open(filepath.Join(t.TempDir(), "discovery.db"))
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
	q := &peer{hello: true}
	s := &Server{store: store, WS: &WSManager{peers: map[int64]*peer{1: q}}}
	s.scheduleConfigCheck(1, q)
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		s.WS.mu.Lock()
		ready := !q.checkingConfigs && !q.nextDiscovery.IsZero()
		s.WS.mu.Unlock()
		if ready {
			return
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatal("failed discovery left peer busy or omitted retry")
}
