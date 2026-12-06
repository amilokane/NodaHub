package sub

import (
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"strconv"
	"strings"

	"github.com/nodahub/nodahub/internal/model"
	"gopkg.in/yaml.v3"
)

// ParseExternalImport accepts Clash/Mihomo YAML subscriptions, Base64-encoded
// proxy URI lists, or plain multi-line proxy URIs.
func ParseExternalImport(content string) ([]model.ExternalNode, []string) {
	trimmed := strings.TrimSpace(strings.TrimPrefix(content, "\uFEFF"))
	if trimmed == "" {
		return []model.ExternalNode{}, []string{}
	}
	if nodes, errs, ok := parseClashYAML(trimmed); ok {
		return nodes, errs
	}
	return ParseExternalURIs(trimmed)
}

type clashDocument struct {
	Proxies []map[string]any `yaml:"proxies"`
}

func parseClashYAML(content string) ([]model.ExternalNode, []string, bool) {
	if !strings.Contains(content, "proxies:") {
		return nil, nil, false
	}
	var doc clashDocument
	if err := yaml.Unmarshal([]byte(content), &doc); err != nil || len(doc.Proxies) == 0 {
		return nil, nil, false
	}
	nodes := make([]model.ExternalNode, 0, len(doc.Proxies))
	errs := []string{}
	for i, raw := range doc.Proxies {
		node, err := parseClashProxy(raw)
		if err != nil {
			name := yamlString(raw["name"])
			if name != "" {
				errs = append(errs, fmt.Sprintf("proxy %q: %s", name, err))
			} else {
				errs = append(errs, fmt.Sprintf("proxy #%d: %s", i+1, err))
			}
			continue
		}
		nodes = append(nodes, node)
	}
	return nodes, errs, true
}

func parseClashProxy(m map[string]any) (model.ExternalNode, error) {
	typ := strings.ToLower(strings.TrimSpace(yamlString(m["type"])))
	name := strings.TrimSpace(yamlString(m["name"]))
	host := strings.TrimSpace(yamlString(m["server"]))
	port := yamlInt(m["port"])
	n := model.ExternalNode{
		Name:    name,
		Host:    host,
		Port:    port,
		Enabled: true,
		Tags:    []string{},
	}
	if n.Name == "" && host != "" && port > 0 {
		n.Name = net.JoinHostPort(host, strconv.Itoa(port))
	}
	var c model.ExternalNodeConfig
	c.Insecure = yamlBool(m["skip-cert-verify"])
	c.Fingerprint = yamlString(m["client-fingerprint"])
	c.ALPN = yamlStringSlice(m["alpn"])

	netType := strings.ToLower(strings.TrimSpace(yamlString(m["network"])))
	switch netType {
	case "", "tcp":
		c.Transport = "tcp"
	case "ws", "grpc", "xhttp":
		c.Transport = netType
	default:
		return n, fmt.Errorf("unsupported transport %q", netType)
	}
	if wsOpts, ok := yamlMap(m["ws-opts"]); ok {
		c.Transport = "ws"
		c.WSPath = yamlString(wsOpts["path"])
		if headers, ok := yamlMap(wsOpts["headers"]); ok {
			c.WSHost = yamlString(headers["Host"])
			if c.WSHost == "" {
				c.WSHost = yamlString(headers["host"])
			}
		}
	}
	if grpcOpts, ok := yamlMap(m["grpc-opts"]); ok {
		c.Transport = "grpc"
		c.GRPCServiceName = yamlString(grpcOpts["grpc-service-name"])
	}
	if xhttpOpts, ok := yamlMap(m["xhttp-opts"]); ok {
		c.Transport = "xhttp"
		c.XHTTPPath = yamlString(xhttpOpts["path"])
		c.XHTTPHost = yamlString(xhttpOpts["host"])
		c.XHTTPMode = yamlString(xhttpOpts["mode"])
	}

	sni := yamlString(m["servername"])
	if sni == "" {
		sni = yamlString(m["sni"])
	}
	c.SNI = sni

	switch typ {
	case "vless":
		n.Protocol = "vless"
		c.UUID = yamlString(m["uuid"])
		c.Flow = yamlString(m["flow"])
		if ropts, ok := yamlMap(m["reality-opts"]); ok {
			c.Security = "reality"
			c.RealityPublicKey = yamlString(ropts["public-key"])
			c.RealityShortID = yamlString(ropts["short-id"])
		} else if yamlBool(m["tls"]) {
			c.Security = "tls"
		} else {
			c.Security = "none"
		}
	case "vmess":
		n.Protocol = "vmess"
		c.UUID = yamlString(m["uuid"])
		if yamlBool(m["tls"]) {
			c.Security = "tls"
		} else {
			c.Security = "none"
		}
	case "trojan":
		n.Protocol = "trojan"
		c.Password = yamlString(m["password"])
		c.Security = "tls"
	case "ss", "shadowsocks":
		n.Protocol = "shadowsocks"
		if yamlString(m["plugin"]) != "" {
			return n, errors.New("Shadowsocks plugins are not supported")
		}
		c.SSMethod = yamlString(m["cipher"])
		c.Password = yamlString(m["password"])
		c.Transport = "tcp"
		c.Security = "none"
	case "hysteria2", "hy2":
		n.Protocol = "hysteria2"
		c.Password = yamlString(m["password"])
		c.Hy2ObfsPass = yamlString(m["obfs-password"])
		c.Hy2UpMbps = parseBandwidthMbps(yamlString(m["up"]))
		c.Hy2DownMbps = parseBandwidthMbps(yamlString(m["down"]))
		c.Transport = "udp"
		c.Security = "tls"
	case "tuic":
		n.Protocol = "tuic"
		c.UUID = yamlString(m["uuid"])
		c.Password = yamlString(m["password"])
		c.TUICCongestion = yamlString(m["congestion-controller"])
		c.Transport = "udp"
		c.Security = "tls"
	case "anytls":
		n.Protocol = "anytls"
		c.Password = yamlString(m["password"])
		c.Transport = "tcp"
		c.Security = "tls"
	default:
		return n, fmt.Errorf("unsupported proxy protocol %q", typ)
	}

	c, err := normalizeExternalConfig(n, c)
	if err != nil {
		return n, err
	}
	rawJSON, err := json.Marshal(c)
	if err != nil {
		return n, err
	}
	n.ConfigJSON = string(rawJSON)
	return n, nil
}

func yamlString(v any) string {
	switch x := v.(type) {
	case string:
		return x
	case int:
		return strconv.Itoa(x)
	case int64:
		return strconv.FormatInt(x, 10)
	case uint64:
		return strconv.FormatUint(x, 10)
	case float64:
		return strconv.FormatFloat(x, 'f', -1, 64)
	default:
		return ""
	}
}

func yamlInt(v any) int {
	switch x := v.(type) {
	case int:
		return x
	case int64:
		return int(x)
	case uint64:
		return int(x)
	case float64:
		return int(x)
	case string:
		n, _ := strconv.Atoi(strings.TrimSpace(x))
		return n
	default:
		return 0
	}
}

func yamlBool(v any) bool {
	switch x := v.(type) {
	case bool:
		return x
	case string:
		return truthy(strings.TrimSpace(x))
	case int:
		return x != 0
	default:
		return false
	}
}

func yamlStringSlice(v any) []string {
	switch x := v.(type) {
	case []any:
		out := make([]string, 0, len(x))
		for _, item := range x {
			if s := strings.TrimSpace(yamlString(item)); s != "" {
				out = append(out, s)
			}
		}
		return out
	case []string:
		return x
	case string:
		return alpnList(x)
	default:
		return nil
	}
}

func yamlMap(v any) (map[string]any, bool) {
	if v == nil {
		return nil, false
	}
	if m, ok := v.(map[string]any); ok {
		return m, true
	}
	return nil, false
}

func parseBandwidthMbps(raw string) int {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return 0
	}
	var digits strings.Builder
	for _, r := range raw {
		if r >= '0' && r <= '9' {
			digits.WriteRune(r)
		} else if digits.Len() > 0 {
			break
		}
	}
	if digits.Len() == 0 {
		return 0
	}
	n, _ := strconv.Atoi(digits.String())
	if strings.Contains(strings.ToLower(raw), "gbps") {
		n *= 1000
	}
	return n
}
