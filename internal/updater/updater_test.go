package updater

import "testing"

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
	sums := valid + "  nodahub-linux-amd64\n" + "abcdef0123456789abcdef0123456789abcdef0123456789abcdef0123456789 *nodahub-linux-arm64\n"
	if got := parseChecksum(sums, "nodahub-linux-amd64"); got != valid {
		t.Fatalf("got %q, want %q", got, valid)
	}
	if got := parseChecksum(sums, "nodahub-linux-arm64"); got == "" {
		t.Fatal("failed to parse binary-mode checksum entry")
	}
	if got := parseChecksum(sums, "missing"); got != "" {
		t.Fatalf("unexpected checksum %q", got)
	}
}
