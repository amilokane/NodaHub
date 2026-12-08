package agent

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	p "github.com/orbishub/orbishub/internal/protocol"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

type fakeDriver struct{}

func (fakeDriver) BinaryName() string                              { return "fake.exe" }
func (fakeDriver) Version(context.Context, string) (string, error) { return "fake", nil }
func (fakeDriver) DownloadSpec(string, string, string) (string, error) {
	return "", errors.New("not used")
}
func (fakeDriver) RunArgs(cfg string) []string {
	return []string{"-test.run=^TestKernelChild$", "--", cfg}
}
func (fakeDriver) Validate(_ context.Context, _ string, cfg string) error {
	b, e := os.ReadFile(cfg)
	if string(b) == `"invalid"` {
		return errors.New("preflight rejected")
	}
	return e
}
func TestKernelChild(t *testing.T) {
	if os.Getenv("ORBISHUB_CHILD") != "1" {
		return
	}
	b, _ := os.ReadFile(os.Args[len(os.Args)-1])
	if string(b) == `"exit"` {
		fmt.Fprintln(os.Stderr, "fatal configuration")
		os.Exit(2)
	}
	fmt.Println("worker ready")
	time.Sleep(time.Minute)
}
func TestApplyRollback(t *testing.T) {
	t.Setenv("ORBISHUB_CHILD", "1")
	s := NewMultiKernelSupervisor(t.TempDir(), map[string]KernelDriver{"fake": fakeDriver{}})
	defer s.Close()
	s.Observe = 200 * time.Millisecond
	k := s.kernels["fake"]
	k.bin, _ = os.Executable()
	apply := func(value string) error {
		return s.ApplyConfig(t.Context(), p.PushKernelConfigPayload{KernelType: "fake", Config: json.RawMessage(`"` + value + `"`), ConfigHash: value, Certificates: []p.CertificateFiles{{ID: 1, CertPEM: value}}})
	}
	if e := apply("good"); e != nil {
		t.Fatal(e)
	}
	for _, bad := range []string{"invalid", "exit"} {
		if e := apply(bad); e == nil || bad == "exit" && !strings.Contains(e.Error(), "fatal configuration") {
			t.Fatal(e)
		}
		cfg, _ := os.ReadFile(k.config())
		cert, _ := os.ReadFile(filepath.Join(k.dir, "certs", "1.crt"))
		st := s.Status()["fake"]
		if string(cfg) != `"good"` || string(cert) != "good" || st.ConfigHash != "good" || !st.Running {
			t.Fatal(string(cfg), string(cert), st)
		}
	}
}
func TestRing(t *testing.T) {
	var r ring
	w := lineWriter{r: &r}
	for i := range 520 {
		fmt.Fprint(&w, "line ")
		fmt.Fprintln(&w, i)
	}
	lines := r.tail(999)
	if len(lines) != 500 || lines[0] != "line 20" || lines[499] != "line 519" {
		t.Fatal(lines)
	}
}
func TestZipSlip(t *testing.T) {
	f, e := os.Create(filepath.Join(t.TempDir(), "a.zip"))
	if e != nil {
		t.Fatal(e)
	}
	z := zip.NewWriter(f)
	for _, name := range []string{"fake.exe", "../escape"} {
		w, e := z.Create(name)
		if e != nil {
			t.Fatal(e)
		}
		fmt.Fprint(w, "content")
	}
	if e = errors.Join(z.Close(), f.Close()); e != nil {
		t.Fatal(e)
	}
	if e = extractBinary(f.Name(), true, "fake.exe", new(strings.Builder)); e == nil {
		t.Fatal("archive traversal accepted")
	}
}

type releaseDriver struct {
	fakeDriver
	url string
}

func (d releaseDriver) DownloadSpec(string, string, string) (string, error) { return d.url, nil }
func (d releaseDriver) Version(_ context.Context, path string) (string, error) {
	b, e := os.ReadFile(path)
	if string(b) == "broken" {
		return "", errors.New("invalid binary")
	}
	return string(b), e
}
func TestInstallUpgrade(t *testing.T) {
	var archive []byte
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write(archive) }))
	defer server.Close()
	d := releaseDriver{url: server.URL + "/release.tar.gz"}
	s := NewMultiKernelSupervisor(t.TempDir(), map[string]KernelDriver{"xray": d})
	defer s.Close()
	install := func(ver string, badHash bool) error {
		var buf bytes.Buffer
		gz := gzip.NewWriter(&buf)
		tw := tar.NewWriter(gz)
		if e := tw.WriteHeader(&tar.Header{Name: "nested/fake.exe", Mode: 0700, Size: int64(len(ver))}); e != nil {
			t.Fatal(e)
		}
		if _, e := fmt.Fprint(tw, ver); e != nil {
			t.Fatal(e)
		}
		if e := errors.Join(tw.Close(), gz.Close()); e != nil {
			t.Fatal(e)
		}
		archive = buf.Bytes()
		hash := fmt.Sprintf("%x", sha256.Sum256(archive))
		if badHash {
			hash = "bad"
		}
		return s.installKernel(t.Context(), p.InstallKernelPayload{KernelType: "xray", Version: ver, SHA256: hash}, server.Client())
	}
	if e := s.InstallKernel(t.Context(), p.InstallKernelPayload{KernelType: "xray", Version: "v1", SHA256: fmt.Sprintf("%x", sha256.Sum256([]byte("x")))}); e == nil {
		t.Fatal("default download client accepted loopback release URL")
	}
	if e := install("v1", false); e != nil {
		t.Fatal(e)
	}
	if e := install("v2", false); e != nil {
		t.Fatal(e)
	}
	if e := install("broken", false); e == nil {
		t.Fatal("accepted invalid binary")
	}
	if e := install("v3", true); e == nil {
		t.Fatal("ignored checksum")
	}
	b, e := os.ReadFile(s.kernels["xray"].bin)
	if e != nil || string(b) != "v2" || s.Status()["xray"].Version != "v2" {
		t.Fatal(string(b), e)
	}
}
