package agent

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/gorilla/websocket"
	"github.com/nodahub/nodahub/internal/crypto"
	p "github.com/nodahub/nodahub/internal/protocol"
	"net"
	"net/http"
	"net/url"
	"os/exec"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

type object = map[string]any

func inject(kind string, raw []byte) ([]byte, error) {
	if kind != "singbox" && kind != "xray" {
		return raw, nil
	}
	var cfg object
	if e := json.Unmarshal(raw, &cfg); e != nil || cfg == nil {
		return nil, errors.New("invalid kernel config")
	}
	l, e := net.Listen("tcp4", "127.0.0.1:0")
	if e != nil {
		return nil, e
	}
	defer l.Close()
	addr := l.Addr().String()
	if kind == "singbox" {
		exp, _ := cfg["experimental"].(object)
		if exp == nil {
			exp = object{}
			cfg["experimental"] = exp
		}
		exp["clash_api"] = object{"external_controller": addr, "secret": crypto.RandomHex(16)}
	} else {
		ins, _ := cfg["inbounds"].([]any)
		cfg["inbounds"] = append(ins, object{"tag": "api-in", "protocol": "dokodemo-door", "listen": "127.0.0.1", "port": l.Addr().(*net.TCPAddr).Port, "settings": object{"address": "127.0.0.1"}})
		cfg["stats"] = object{}
		cfg["policy"] = object{"levels": object{"0": object{"statsUserUplink": true, "statsUserDownlink": true}}, "system": object{"statsInboundUplink": true, "statsInboundDownlink": true}}
		cfg["api"] = object{"tag": "api", "services": []string{"StatsService"}}
		route, _ := cfg["routing"].(object)
		if route == nil {
			route = object{}
			cfg["routing"] = route
		}
		rules, _ := route["rules"].([]any)
		route["rules"] = append([]any{object{"type": "field", "inboundTag": []string{"api-in"}, "outboundTag": "api"}}, rules...)
	}
	return json.Marshal(cfg)
}

type count struct{ Upload, Download int64 }
type key struct{ tag, user string }
type connStat struct {
	ID string
	count
	Metadata struct{ Inbound, InboundUser, InboundName, InboundTag, User string }
}
type snapshot struct {
	Connections                []connStat
	UploadTotal, DownloadTotal int64
}
type TrafficCollector struct {
	seeded       bool
	mu           sync.Mutex
	pending      map[key]count
	prev         map[string]connStat
	total, rate  count
	last         time.Time
	addr, secret string
}

func delta(n, o int64) int64 {
	if n < o {
		return max(0, n)
	}
	return n - o
}
func (c *TrafficCollector) add(k key, u, d int64) {
	if u+d == 0 {
		return
	}
	if c.pending == nil {
		c.pending = map[key]count{}
	}
	v := c.pending[k]
	c.pending[k] = count{v.Upload + u, v.Download + d}
}
func (c *TrafficCollector) rates(u, d int64) {
	now := time.Now()
	sec := now.Sub(c.last).Seconds()
	if !c.last.IsZero() && sec > 0 {
		c.rate = count{int64(float64(u) / sec), int64(float64(d) / sec)}
	}
	c.last = now
}
func identity(v connStat) string {
	if v.Metadata.InboundUser != "" {
		return v.Metadata.InboundUser
	}
	return v.Metadata.User
}
func (c *TrafficCollector) sample(s snapshot) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.seeded {
		c.prev = map[string]connStat{}
		for _, v := range s.Connections {
			c.prev[v.ID] = v
		}
		c.total = count{s.UploadTotal, s.DownloadTotal}
		c.seeded = true
		c.last = time.Now()
		return
	}
	next := map[string]connStat{}
	var up, down int64
	for _, v := range s.Connections {
		old := c.prev[v.ID]
		u, d := delta(v.Upload, old.Upload), delta(v.Download, old.Download)
		tag := v.Metadata.InboundTag
		if tag == "" {
			tag = v.Metadata.InboundName
		}
		if tag == "" {
			tag = v.Metadata.Inbound
		}
		c.add(key{tag, identity(v)}, u, d)
		up += u
		down += d
		next[v.ID] = v
	}
	u, d := delta(s.UploadTotal, c.total.Upload), delta(s.DownloadTotal, c.total.Download)
	c.add(key{}, max(0, u-up), max(0, d-down))
	c.rates(max(up, u), max(down, d))
	c.total = count{s.UploadTotal, s.DownloadTotal}
	c.prev = next
}
func (c *TrafficCollector) clash(ctx context.Context, addr, secret string) {
	for ctx.Err() == nil {
		ws, _, e := websocket.DefaultDialer.DialContext(ctx, "ws://"+addr+"/connections?interval=1000&token="+url.QueryEscape(secret), http.Header{"Authorization": []string{"Bearer " + secret}})
		if e == nil {
			stop := context.AfterFunc(ctx, func() { ws.Close() })
			ws.SetReadLimit(16 << 20)
			for {
				var s snapshot
				ws.SetReadDeadline(time.Now().Add(5 * time.Second))
				if ws.ReadJSON(&s) != nil {
					break
				}
				c.sample(s)
			}
			stop()
			ws.Close()
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(time.Second):
		}
	}
}
func (c *TrafficCollector) KickUser(ctx context.Context, v p.KickUserPayload) error {
	c.mu.Lock()
	var ids []string
	for id, st := range c.prev {
		if v.All || slices.Contains(v.Identifiers, identity(st)) || v.UserID != "" && v.UserID == identity(st) {
			ids = append(ids, id)
		}
	}
	addr, sec := c.addr, c.secret
	c.mu.Unlock()
	for _, id := range ids {
		req, e := http.NewRequestWithContext(ctx, "DELETE", "http://"+addr+"/connections/"+url.PathEscape(id), nil)
		if e != nil {
			return e
		}
		req.Header.Set("Authorization", "Bearer "+sec)
		client := http.Client{Timeout: 5 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
		r, e := client.Do(req)
		if e != nil {
			return e
		}
		r.Body.Close()
		if r.StatusCode/100 != 2 {
			return errors.New("kick rejected")
		}
	}
	return nil
}
func parseXray(raw []byte) (map[key]count, error) {
	var data struct {
		Stat []struct {
			Name  string
			Value json.Number
		}
	}
	if e := json.Unmarshal(raw, &data); e != nil {
		return nil, e
	}
	out := map[key]count{}
	var users, total count
	for _, stat := range data.Stat {
		p := strings.Split(stat.Name, ">>>")
		if len(p) != 4 || p[2] != "traffic" || p[0] != "user" && p[0] != "inbound" || p[0] == "inbound" && p[1] == "api-in" {
			continue
		}
		n, e := stat.Value.Int64()
		if e != nil || n < 0 {
			return nil, errors.New("invalid xray counter")
		}
		v := count{}
		if p[3] == "uplink" {
			v.Upload = n
		} else if p[3] == "downlink" {
			v.Download = n
		} else {
			continue
		}
		if p[0] == "user" {
			k := key{user: p[1]}
			old := out[k]
			out[k] = count{old.Upload + v.Upload, old.Download + v.Download}
			users.Upload += v.Upload
			users.Download += v.Download
		} else {
			total.Upload += v.Upload
			total.Download += v.Download
		}
	}
	out[key{}] = count{max(0, total.Upload-users.Upload), max(0, total.Download-users.Download)}
	return out, nil
}
func (c *TrafficCollector) run(ctx context.Context, kind, bin string, raw []byte) {
	var cfg struct {
		Experimental struct {
			Clash struct {
				Addr   string `json:"external_controller"`
				Secret string
			} `json:"clash_api"`
		}
		Inbounds []struct {
			Tag, Listen string
			Port        int
		}
	}
	if json.Unmarshal(raw, &cfg) != nil {
		return
	}
	addr, secret := cfg.Experimental.Clash.Addr, cfg.Experimental.Clash.Secret
	if kind == "xray" {
		for _, i := range cfg.Inbounds {
			if i.Tag == "api-in" {
				addr = net.JoinHostPort(i.Listen, strconv.Itoa(i.Port))
			}
		}
	}
	host, _, e := net.SplitHostPort(addr)
	if e != nil || !net.ParseIP(host).IsLoopback() {
		return
	}
	c.mu.Lock()
	c.seeded = false
	c.prev = nil
	c.total = count{}
	c.last = time.Now()
	c.addr, c.secret = addr, secret
	c.mu.Unlock()
	defer func() { c.mu.Lock(); c.prev = nil; c.rate = count{}; c.mu.Unlock() }()
	if kind == "singbox" && secret != "" {
		c.clash(ctx, addr, secret)
	} else if kind == "xray" {
		t := time.NewTicker(10 * time.Second)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
				job, cancel := context.WithTimeout(ctx, 8*time.Second)
				raw, e := exec.CommandContext(job, bin, "api", "statsquery", "--server="+addr, "-reset").Output()
				cancel()
				if e != nil {
					continue
				}
				v, e := parseXray(raw)
				if e != nil {
					continue
				}
				c.mu.Lock()
				var u, d int64
				for k, x := range v {
					c.add(k, x.Upload, x.Download)
					u += x.Upload
					d += x.Download
				}
				c.rates(u, d)
				c.mu.Unlock()
			}
		}
	}
}
func (s *MultiKernelSupervisor) traffic(drain bool) (out []p.TrafficReportPayload, h p.HeartbeatPayload) {
	for _, k := range s.kernels {
		c := &k.collector
		c.mu.Lock()
		h.ActiveConnections += len(c.prev)
		h.UpRate += c.rate.Upload
		h.DownRate += c.rate.Download
		if drain {
			for k, v := range c.pending {
				out = append(out, p.TrafficReportPayload{UserIdentifier: k.user, InboundTag: k.tag, Upload: v.Upload, Download: v.Download})
			}
			clear(c.pending)
		}
		c.mu.Unlock()
	}
	return
}
