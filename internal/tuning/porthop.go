package tuning

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/nodahub/nodahub/internal/kernel/spec"
	p "github.com/nodahub/nodahub/internal/protocol"
)

type portHopHost interface {
	portHopBackend() string
	syncPortHops(context.Context, []p.PortHopRule) error
}

// ValidatePortHopRules validates and canonicalizes port hopping rules before kernel/firewall writes.
func ValidatePortHopRules(rules []p.PortHopRule) ([]p.PortHopRule, error) {
	if len(rules) > 32 {
		return nil, errors.New("at most 32 port hopping rules are allowed")
	}
	seenListen := make(map[int]bool, len(rules))
	var allRanges []spec.PortHopRange
	out := make([]p.PortHopRule, 0, len(rules))
	for _, r := range rules {
		if r.ListenPort < 1 || r.ListenPort > 65535 {
			return nil, fmt.Errorf("invalid listen port %d", r.ListenPort)
		}
		if seenListen[r.ListenPort] {
			return nil, fmt.Errorf("duplicate listen port %d", r.ListenPort)
		}
		seenListen[r.ListenPort] = true
		joined := strings.Join(r.PortRanges, ",")
		parsed, normalized, err := spec.ParsePortHopRanges(joined)
		if err != nil {
			return nil, err
		}
		if len(parsed) == 0 {
			continue
		}
		allRanges = append(allRanges, parsed...)
		out = append(out, p.PortHopRule{
			ListenPort: r.ListenPort,
			PortRanges: strings.Split(normalized, ","),
		})
	}
	slices.SortFunc(allRanges, func(a, b spec.PortHopRange) int {
		if a.Start != b.Start {
			return a.Start - b.Start
		}
		return a.End - b.End
	})
	for i := 1; i < len(allRanges); i++ {
		if allRanges[i].Start <= allRanges[i-1].End {
			return nil, errors.New("port hopping ranges overlap across inbounds")
		}
	}
	slices.SortFunc(out, func(a, b p.PortHopRule) int { return a.ListenPort - b.ListenPort })
	return out, nil
}
