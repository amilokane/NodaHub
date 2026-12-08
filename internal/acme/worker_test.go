package acme

import (
	"context"
	"encoding/json"
	"errors"
	"net/http/httptest"
	"os"
	"os/exec"
	"testing"
	"time"
)

// Run as a child of TestLegoWorker. Exercise the real pipes and cancellation
// without sending credentials to a CA or requiring a public DNS zone.
func TestLegoWorkerChild(t *testing.T) {
	mode := os.Getenv("ORBISHUB_TEST_ACME_WORKER")
	if mode == "" {
		return
	}
	h := workerHTTP01{in: json.NewDecoder(os.Stdin), out: json.NewEncoder(os.Stdout)}
	var req issueRequest
	if err := h.in.Decode(&req); err != nil {
		t.Fatal(err)
	}
	if err := h.Present("", "test-token", "test-answer"); err != nil {
		t.Fatal(err)
	}
	if mode == "blocked" {
		time.Sleep(time.Minute)
	}
	if err := h.out.Encode(issueEvent{CertPEM: "new cert", KeyPEM: "new key"}); err != nil {
		t.Fatal(err)
	}
	os.Exit(0)
}

func TestLegoWorker(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	for _, mode := range []string{"success", "blocked"} {
		t.Run(mode, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
			defer cancel()
			cmd := exec.CommandContext(ctx, exe, "-test.run=^TestLegoWorkerChild$")
			cmd.Env = append(os.Environ(), "ORBISHUB_TEST_ACME_WORKER="+mode)
			var issuer LegoIssuer
			done := make(chan error, 1)
			go func() {
				cert, key, err := issuer.runWorker(ctx, cmd, issueRequest{})
				if err == nil && (cert != "new cert" || key != "new key") {
					err = errors.New("lost result from worker")
				}
				done <- err
			}()
			request := httptest.NewRequest("GET", "/.well-known/acme-challenge/test-token", nil)
			if mode == "blocked" {
				for {
					w := httptest.NewRecorder()
					issuer.ServeHTTP(w, request)
					if w.Code == 200 && w.Body.String() == "test-answer" {
						break
					}
					select {
					case <-ctx.Done():
						t.Fatal("child never published challenge")
					case <-time.After(time.Millisecond):
					}
				}
				cancel()
			}
			select {
			case err := <-done:
				if mode == "blocked" && !errors.Is(err, context.Canceled) || mode == "success" && err != nil {
					t.Fatal(mode, err)
				}
			case <-time.After(3 * time.Second):
				t.Fatal("child process did not exit")
			}
			w := httptest.NewRecorder()
			issuer.ServeHTTP(w, request)
			if cmd.ProcessState == nil || w.Code != 404 {
				t.Fatal("worker or HTTP token survived")
			}
		})
	}
}
