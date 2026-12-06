package agent

import (
	"path/filepath"
	"testing"
)

func TestHostTuningWithoutHelper(t *testing.T) {
	socket := filepath.Join(t.TempDir(), "absent.sock")
	for _, raw := range []string{
		`{"action":"status","path":"/tmp/other"}`,
		`{"action":"apply","operation_id":"invalid"}`,
		`{"action":"unknown"}`,
		`{"action":"status"} {}`,
		`{"action":"apply","operation_id":"8b2447b4-6d15-4231-9114-17d0113bd5d2"}`,
	} {
		r := handleHostTuning(t.Context(), []byte(raw), socket)
		if r.OK || r.Error == "" {
			t.Errorf("accepted invalid/unavailable operation: %s", raw)
		}
	}
	r := handleHostTuning(t.Context(), []byte(`{"action":"status"}`), socket)
	if !r.OK || r.Status.Writable {
		t.Fatalf("missing read-only fallback: %+v", r)
	}
}
