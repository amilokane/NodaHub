package spec

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
)

type PortHopRange struct {
	Start int
	End   int
}

func (r PortHopRange) String() string {
	if r.Start == r.End {
		return strconv.Itoa(r.Start)
	}
	return fmt.Sprintf("%d-%d", r.Start, r.End)
}

func (r PortHopRange) ColonString() string {
	return fmt.Sprintf("%d:%d", r.Start, r.End)
}

// ParsePortHopRanges parses and validates comma-separated UDP port hopping ranges
// (e.g. "20000-20999" or "20000-20499,30000-30499").
func ParsePortHopRanges(raw string) ([]PortHopRange, string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, "", nil
	}
	parts := strings.Split(raw, ",")
	if len(parts) > 8 {
		return nil, "", errors.New("at most 8 port hopping ranges are allowed")
	}
	out := make([]PortHopRange, 0, len(parts))
	for _, part := range parts {
		token := strings.TrimSpace(part)
		if token == "" {
			return nil, "", errors.New("empty port hopping range")
		}
		sep := "-"
		if strings.Contains(token, ":") && !strings.Contains(token, "-") {
			sep = ":"
		}
		var start, end int
		if a, b, ok := strings.Cut(token, sep); ok {
			p1, err1 := strconv.Atoi(strings.TrimSpace(a))
			p2, err2 := strconv.Atoi(strings.TrimSpace(b))
			if err1 != nil || err2 != nil || p1 < 1 || p2 > 65535 || p1 > p2 {
				return nil, "", fmt.Errorf("invalid port hopping range %q", token)
			}
			if p2-p1 > 10000 {
				return nil, "", fmt.Errorf("port hopping range %q exceeds 10000 ports", token)
			}
			start, end = p1, p2
		} else {
			p, err := strconv.Atoi(token)
			if err != nil || p < 1 || p > 65535 {
				return nil, "", fmt.Errorf("invalid port hopping port %q", token)
			}
			start, end = p, p
		}
		out = append(out, PortHopRange{Start: start, End: end})
	}
	slices.SortFunc(out, func(a, b PortHopRange) int {
		if a.Start != b.Start {
			return a.Start - b.Start
		}
		return a.End - b.End
	})
	for i := 1; i < len(out); i++ {
		if out[i].Start <= out[i-1].End {
			return nil, "", errors.New("overlapping port hopping ranges")
		}
	}
	formatted := make([]string, len(out))
	for i, r := range out {
		formatted[i] = r.String()
	}
	return out, strings.Join(formatted, ","), nil
}

// SingboxServerPorts converts normalized port ranges into sing-box 1.11+ server_ports format ("start:end").
func SingboxServerPorts(raw string) []string {
	ranges, _, err := ParsePortHopRanges(raw)
	if err != nil || len(ranges) == 0 {
		return nil
	}
	out := make([]string, len(ranges))
	for i, r := range ranges {
		out[i] = r.ColonString()
	}
	return out
}
