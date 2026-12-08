package agent

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"testing"

	p "github.com/orbishub/orbishub/internal/protocol"
)

type releaseTransport func(*http.Request) (*http.Response, error)

func (f releaseTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestInstallArchiveVerification(t *testing.T) {
	const asset = "https://github.com/XTLS/Xray-core/releases/download/v1.2.3/kernel.zip"
	const releaseAPI = "https://api.github.com/repos/XTLS/Xray-core/releases/"
	const mirror = "https://mirror.example"
	var archive bytes.Buffer
	z := zip.NewWriter(&archive)
	f, err := z.Create("fake.exe")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := io.WriteString(f, "verified executable"); err != nil {
		t.Fatal(err)
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	hash := fmt.Sprintf("%x", sha256.Sum256(archive.Bytes()))
	wrong := strings.Repeat("0", 64)
	for _, tc := range []struct {
		name, version, proxy, pin, official, wantErr string
		wantMetadata, wantArchive                    bool
	}{
		{"official latest", "latest", "", "", hash, "", true, true},
		{"verified mirror", "1.2.3", mirror, "", hash, "", true, true},
		{"mirror without digest", "v1.2.3", mirror, "", "", "supply its SHA256", true, false},
		{"mirror tampered", "v1.2.3", mirror, "", wrong, "mismatch", true, true},
		{"explicit match", "v1.2.3", mirror, strings.ToUpper(hash), "", "", false, true},
		{"explicit mismatch", "v1.2.3", mirror, wrong, hash, "mismatch", false, true},
		{"invalid pin", "v1.2.3", mirror, "xyz", hash, "64 hexadecimal", false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			metadata, downloaded := false, false
			release := releaseAPI + "tags/v1.2.3"
			if tc.version == "latest" {
				release = releaseAPI + "latest"
			}
			client := &http.Client{Transport: releaseTransport(func(r *http.Request) (*http.Response, error) {
				var data io.Reader
				switch r.URL.String() {
				case release:
					metadata = true
					data = strings.NewReader(fmt.Sprintf(`{"tag_name":"v1.2.3","assets":[{"browser_download_url":"another-archive","digest":"sha256:%s"},{"browser_download_url":%q,"digest":"sha256:%s"}]}`, hash, asset, tc.official))
				case strings.TrimPrefix(tc.proxy+"/", "/") + asset:
					downloaded = true
					data = bytes.NewReader(archive.Bytes())
				default:
					t.Fatalf("unexpected URL %s", r.URL)
				}
				return &http.Response{StatusCode: 200, Body: io.NopCloser(data), Header: http.Header{}}, nil
			})}
			s := NewMultiKernelSupervisor(t.TempDir(), map[string]KernelDriver{"xray": releaseDriver{url: asset}})
			defer s.Close()
			err := s.installKernel(t.Context(), p.InstallKernelPayload{KernelType: "xray", Version: tc.version, GitHubProxy: tc.proxy, SHA256: tc.pin}, client)
			if tc.wantErr == "" && err != nil || tc.wantErr != "" && (err == nil || !strings.Contains(err.Error(), tc.wantErr)) {
				t.Fatalf("got %v, expected error substring %q", err, tc.wantErr)
			}
			if metadata != tc.wantMetadata || downloaded != tc.wantArchive {
				t.Fatalf("metadata %v, archive %v", metadata, downloaded)
			}
			b, err := os.ReadFile(s.kernels["xray"].bin)
			if tc.wantErr == "" && (err != nil || string(b) != "verified executable") || tc.wantErr != "" && !os.IsNotExist(err) {
				t.Fatalf("unexpected installed executable, read error %v", err)
			}
		})
	}
}
