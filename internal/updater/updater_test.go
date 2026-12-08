package updater

import (
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestCompareVersions(t *testing.T) {
	cases := []struct {
		a, b string
		want int
	}{
		{"1.0.8", "1.0.9", -1},
		{"1.0.9", "1.0.10", -1},
		{"v1.0.8", "1.0.8", 0},
		{"1.0.8+dirty", "v1.0.8", 0},
		{"1.1.0", "1.0.99", 1},
		{"2.0.0", "v1.9.9", 1},
	}
	for _, tc := range cases {
		if got := CompareVersions(tc.a, tc.b); got != tc.want {
			t.Errorf("CompareVersions(%q, %q) = %d, want %d", tc.a, tc.b, got, tc.want)
		}
	}
}

func TestParseChecksum(t *testing.T) {
	valid := "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
	sums := valid + "  orbishub-linux-amd64\n" + "abcdef0123456789abcdef0123456789abcdef0123456789abcdef0123456789 *orbishub-linux-arm64\n"
	if got := parseChecksum(sums, "orbishub-linux-amd64"); got != valid {
		t.Fatalf("got %q, want %q", got, valid)
	}
	if got := parseChecksum(sums, "orbishub-linux-arm64"); got == "" {
		t.Fatal("failed to parse binary-mode checksum entry")
	}
	if got := parseChecksum(sums, "missing"); got != "" {
		t.Fatalf("unexpected checksum %q", got)
	}
}

type releaseTransport func(*http.Request) (*http.Response, error)

func (f releaseTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
func TestUpdateReleaseProxyFallback(t *testing.T) {
	const endpoint = "https://api.github.com/repos/" + ReleaseRepo + "/releases/latest"
	attempts := 0
	client := &http.Client{Transport: releaseTransport(func(r *http.Request) (*http.Response, error) {
		attempts++
		switch attempts {
		case 1:
			deadline, ok := r.Context().Deadline()
			if !ok || time.Until(deadline) > 6*time.Second || r.URL.String() != endpoint {
				t.Errorf("direct attempt %s deadline %v", r.URL, deadline)
			}
			return nil, errors.New("direct unavailable")
		case 2:
			if r.URL.String() != "https://proxy.example/"+endpoint {
				t.Errorf("fallback URL %s", r.URL)
			}
			return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"tag_name":"v1"}`))}, nil
		default:
			return nil, errors.New("unexpected retry")
		}
	})}
	info, err := FetchLatestRelease(t.Context(), client, "https://proxy.example/", true)
	if err != nil || info.TagName != "v1" || attempts != 2 {
		t.Fatalf("release %+v, attempts %d, err %v", info, attempts, err)
	}
}
