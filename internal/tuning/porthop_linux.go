//go:build linux

package tuning

import (
	"bytes"
	"context"
	"fmt"
	"os/exec"
	"strconv"
	"strings"
	"sync/atomic"

	"github.com/orbishub/orbishub/internal/kernel/spec"
	p "github.com/orbishub/orbishub/internal/protocol"
)

const (
	nftTableName = "orbishub_hy2"
	iptChainName = "ORBISHUB_HY2_HOP"
)

var activePortHopBackend atomic.Value

func (linuxHost) portHopBackend() string {
	if v, ok := activePortHopBackend.Load().(string); ok && v != "" {
		return v
	}
	if _, err := exec.LookPath("nft"); err == nil {
		return "nftables"
	}
	if _, err := exec.LookPath("iptables"); err == nil {
		return "iptables"
	}
	return "none"
}

func (h linuxHost) syncPortHops(ctx context.Context, rules []p.PortHopRule) error {
	_, hasNFT := exec.LookPath("nft")
	_, hasIPT := exec.LookPath("iptables")
	backend, err := syncPortHopsWithFallback(ctx, hasNFT == nil, hasIPT == nil, applyPortHopsNFT, applyPortHopsIPTables, rules)
	if err == nil {
		activePortHopBackend.Store(backend)
	}
	return err
}

func buildNFTPortHopScript(rules []p.PortHopRule) (string, error) {
	var b strings.Builder
	b.WriteString("table inet " + nftTableName + "\n")
	b.WriteString("delete table inet " + nftTableName + "\n")
	if len(rules) == 0 {
		return b.String(), nil
	}
	b.WriteString("table inet " + nftTableName + " {\n")
	b.WriteString("  chain prerouting {\n")
	b.WriteString("    type nat hook prerouting priority dstnat; policy accept;\n")
	for _, r := range rules {
		parsed, _, err := spec.ParsePortHopRanges(strings.Join(r.PortRanges, ","))
		if err != nil {
			return "", err
		}
		if len(parsed) == 0 {
			continue
		}
		elems := make([]string, len(parsed))
		for i, pr := range parsed {
			elems[i] = pr.String()
		}
		fmt.Fprintf(&b, "    udp dport { %s } redirect to :%d\n", strings.Join(elems, ", "), r.ListenPort)
	}
	b.WriteString("  }\n}\n")
	return b.String(), nil
}

func applyPortHopsNFT(ctx context.Context, rules []p.PortHopRule) error {
	script, err := buildNFTPortHopScript(rules)
	if err != nil {
		return err
	}
	cmd := exec.CommandContext(ctx, "nft", "-f", "-")
	cmd.Stdin = strings.NewReader(script)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			return err
		}
		return fmt.Errorf("nftables port hopping: %s", msg)
	}
	return nil
}

func applyPortHopsIPTables(ctx context.Context, rules []p.PortHopRule) error {
	bins := []string{"iptables"}
	if _, err := exec.LookPath("ip6tables"); err == nil {
		bins = append(bins, "ip6tables")
	}
	for _, bin := range bins {
		if err := syncIPTablesBin(ctx, bin, rules); err != nil {
			if bin == "ip6tables" {
				continue // IPv6 NAT table may be absent on some kernels.
			}
			return err
		}
	}
	return nil
}

func syncIPTablesBin(ctx context.Context, bin string, rules []p.PortHopRule) error {
	run := func(args ...string) error {
		cmd := exec.CommandContext(ctx, bin, args...)
		var stderr bytes.Buffer
		cmd.Stderr = &stderr
		if err := cmd.Run(); err != nil {
			if msg := strings.TrimSpace(stderr.String()); msg != "" {
				return fmt.Errorf("%s %s: %s", bin, strings.Join(args, " "), msg)
			}
			return err
		}
		return nil
	}
	if len(rules) == 0 {
		_ = run("-t", "nat", "-D", "PREROUTING", "-j", iptChainName)
		_ = run("-t", "nat", "-F", iptChainName)
		_ = run("-t", "nat", "-X", iptChainName)
		return nil
	}
	_ = run("-t", "nat", "-N", iptChainName)
	if err := run("-t", "nat", "-F", iptChainName); err != nil {
		return err
	}
	if err := run("-t", "nat", "-C", "PREROUTING", "-j", iptChainName); err != nil {
		if err := run("-t", "nat", "-I", "PREROUTING", "1", "-j", iptChainName); err != nil {
			return err
		}
	}
	for _, r := range rules {
		parsed, _, err := spec.ParsePortHopRanges(strings.Join(r.PortRanges, ","))
		if err != nil {
			return err
		}
		for _, pr := range parsed {
			specPort := strconv.Itoa(pr.Start)
			if pr.Start != pr.End {
				specPort = pr.ColonString()
			}
			if err := run("-t", "nat", "-A", iptChainName, "-p", "udp", "--dport", specPort, "-j", "REDIRECT", "--to-ports", strconv.Itoa(r.ListenPort)); err != nil {
				return err
			}
		}
	}
	return nil
}
