package tuning

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	p "github.com/orbishub/orbishub/internal/protocol"
)

type fakeHost struct {
	s      profile
	fault  string
	writes []p.TuningChange
}

func (f *fakeHost) inspect(context.Context) (profile, error) { return f.s, nil }
func (f *fakeHost) set(_ context.Context, _ profile, key, v string) error {
	if f.fault == key {
		f.fault = ""
		return errors.New("simulated kernel write failure")
	}
	f.writes = append(f.writes, p.TuningChange{Key: key, Before: value(f.s, key), After: v})
	switch key {
	case congestion:
		f.s.Congestion = v
	case defaultQueue:
		f.s.DefaultQdisc = v
	case activeQueue:
		f.s.ActiveQdisc = v
		f.s.SimpleQueue = v == "pfifo_fast"
		f.s.OwnedQueue = v == "fq"
	default:
		return errors.New("unsupported")
	}
	return nil
}
func machine() *fakeHost {
	return &fakeHost{s: profile{TuningSnapshot: p.TuningSnapshot{Interface: "eth0", Congestion: "cubic", DefaultQdisc: "pfifo_fast", ActiveQdisc: "pfifo_fast", Available: []string{"reno", "cubic", "bbr"}}, MAC: "00:00:00:00:00:01", SimpleQueue: true}}
}
func TestTuningLifecycle(t *testing.T) {
	for _, mode := range []string{"confirm", "timeout", "restart", "cancel", "write_error"} {
		t.Run(mode, func(t *testing.T) {
			h := machine()
			base := h.s
			file := filepath.Join(t.TempDir(), "journal")
			e, err := openEngine(h, file)
			if err != nil {
				t.Fatal(err)
			}
			now := time.Now()
			e.now = func() time.Time { return now }
			call := func(act, id string) p.TuningReply {
				return e.run(t.Context(), p.TuningRequest{Action: act, OperationID: id})
			}
			if mode == "write_error" {
				h.fault = defaultQueue
			}
			result := call("apply", "job")
			if mode == "write_error" {
				if result.OK || result.Status.Current.State != "failed" || !reflect.DeepEqual(h.s, base) {
					t.Fatal(result, h.s)
				}
				return
			}
			if !result.OK || result.Status.Current.State != "awaiting_confirm" || len(result.Status.Current.Changes) != 3 {
				t.Fatal(result)
			}
			if another := call("apply", "different"); another.OK {
				t.Fatal(another)
			}
			if dup := call("apply", "job"); !dup.OK || len(h.writes) != 3 {
				t.Fatal(dup, h.writes)
			}
			if bad := call("confirm", "wrong"); bad.OK {
				t.Fatal(bad)
			}
			switch mode {
			case "confirm":
				if result = call("confirm", "job"); !result.OK || !result.Status.CanRollback {
					t.Fatal(result)
				}
				h.s = base
				e, err = openEngine(h, file)
				if err != nil {
					t.Fatal(err)
				}
				if err = e.boot(t.Context(), "new-boot"); err != nil || h.s.Congestion != "bbr" || h.s.ActiveQdisc != "fq" {
					t.Fatal(err, h.s)
				}
				if result = call("apply", "no-change"); !result.OK || result.Status.Current.State != "unchanged" || !result.Status.CanRollback {
					t.Fatal(result)
				}
				if result = call("rollback", "undo"); !result.OK || result.Status.CanRollback || result.Status.Current.State != "rolled_back" {
					t.Fatal(result)
				}
			case "restart":
				e, err = openEngine(h, file)
				if err != nil {
					t.Fatal(err)
				}
				if err = e.boot(t.Context(), "same-boot"); err != nil {
					t.Fatal(err)
				}
			case "timeout":
				now = now.Add(confirmationWindow + time.Second)
				if err = e.watchdog(t.Context(), false); err != nil {
					t.Fatal(err)
				}
				if result = call("confirm", "job"); result.OK {
					t.Fatal(result)
				}
			case "cancel":
				if result = call("cancel", "job"); !result.OK || result.Status.Current.State != "cancelled" {
					t.Fatal(result)
				}
			}
			if !reflect.DeepEqual(h.s, base) {
				t.Fatal("original profile was not restored", base, h.s)
			}
		})
	}
}
func TestPreserveQueuesAndDrift(t *testing.T) {
	h := machine()
	h.s.ActiveQdisc = "htb"
	h.s.SimpleQueue = false
	changes, _ := plan(h.s)
	if len(changes) != 1 || changes[0].Key != congestion {
		t.Fatal(changes)
	}
	h.s.Available = nil
	if changes, _ = plan(h.s); len(changes) != 0 {
		t.Fatal(changes)
	}
	file := filepath.Join(t.TempDir(), "journal")
	h = machine()
	e, err := openEngine(h, file)
	if err != nil {
		t.Fatal(err)
	}
	e.run(t.Context(), p.TuningRequest{Action: "apply", OperationID: "job"})
	h.s.ActiveQdisc = "htb"
	r := e.run(t.Context(), p.TuningRequest{Action: "cancel", OperationID: "job"})
	if r.OK || r.Status.Current.State != "failed" || h.s.ActiveQdisc != "htb" {
		t.Fatal(r, h.s)
	}
}
func TestKernelQueueProfiles(t *testing.T) {
	for _, test := range []struct {
		data   string
		simple bool
	}{
		{`[{"kind":"pfifo_fast","root":true,"handle":"0:","options":{"bands":3,"priomap":[1,2,2,2,1,2,0,0,1,1,1,1,1,1,1,1],"multiqueue":false}}]`, true},
		{`[{"kind":"pfifo_fast","root":true,"handle":"10:","options":{}}]`, false},
		{`[{"kind":"pfifo_fast","root":true,"handle":"0:","options":{"unknown":1}}]`, false},
		{`[{"kind":"pfifo_fast","root":true,"handle":"0:"},{"kind":"ingress","handle":"ffff:"}]`, false},
		{`[{"kind":"fq_codel","root":true,"handle":"0:","options":{"limit":1024}}]`, false},
	} {
		_, simple, _ := queueProfile([]byte(test.data), 1514)
		if simple != test.simple {
			t.Fatal(test)
		}
	}
}

func TestRecoverOnlyAttemptedChanges(t *testing.T) {
	h := machine()
	changes, _ := plan(h.s)
	file := filepath.Join(t.TempDir(), "state")
	e, err := openEngine(h, file)
	if err != nil {
		t.Fatal(err)
	}
	// Power fails after setting the first field. Another administrator
	// independently changed a later field to its proposed value.
	h.s.Congestion = "bbr"
	h.s.DefaultQdisc = "fq"
	first := 1
	operation := applied{Interface: h.s.Interface, MAC: h.s.MAC, Changes: changes}
	err = e.save(diskState{Current: &p.TuningOperation{ID: "crash", Action: "apply", State: "running"},
		Pending: &pending{Operation: operation, Attempted: &first, Deadline: time.Now().Add(time.Minute).Unix()}})
	if err != nil {
		t.Fatal(err)
	}
	e, err = openEngine(h, file)
	if err != nil {
		t.Fatal(err)
	}
	if err = e.watchdog(t.Context(), true); err != nil {
		t.Fatal(err)
	}
	if h.s.DefaultQdisc != "fq" || h.s.Congestion != "cubic" || e.state.Current.State != "rolled_back" {
		t.Fatalf("unexpected recovery: %+v, %+v", h.s, e.state.Current)
	}
}

func TestInvalidPendingJournal(t *testing.T) {
	file := filepath.Join(t.TempDir(), "state")
	if err := os.WriteFile(file, []byte(`{"Pending":{}}`), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := openEngine(machine(), file); err == nil {
		t.Fatal("accepted incomplete operation")
	}
}
