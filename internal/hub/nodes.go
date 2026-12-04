package hub

import (
	"encoding/json"
	"fmt"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/nodahub/nodahub/internal/model"
)

// Decode only administrator-editable fields. Runtime state and credentials are server-owned.
func editNode(w http.ResponseWriter, r *http.Request, n *model.Node) bool {
	in := struct {
		Name       *string         `json:"name"`
		Host       *string         `json:"host"`
		Tags       *[]string       `json:"tags"`
		Enabled    *bool           `json:"enabled"`
		Limit      *int64          `json:"traffic_limit"`
		Multiplier *float64        `json:"traffic_multiplier"`
		Reset      *int            `json:"reset_day"`
		Expire     json.RawMessage `json:"expire_at"`
		Remark     *string         `json:"remark"`
	}{}
	if !body(w, r, &in) {
		return false
	}
	if in.Name != nil {
		n.Name = strings.TrimSpace(*in.Name)
	}
	if in.Host != nil {
		n.Host = *in.Host
	}
	if in.Tags != nil {
		n.Tags = *in.Tags
	}
	if in.Enabled != nil {
		n.Enabled = *in.Enabled
	}
	if in.Limit != nil {
		n.TrafficLimit = *in.Limit
	}
	if in.Multiplier != nil {
		n.TrafficMultiplier = *in.Multiplier
	}
	if in.Reset != nil {
		n.ResetDay = *in.Reset
	}
	if in.Expire != nil {
		if json.Unmarshal(in.Expire, &n.ExpireAt) != nil {
			fail(w, 400, "invalid expiration date")
			return false
		}
	}
	if in.Remark != nil {
		n.Remark = *in.Remark
	}
	if n.Name == "" || n.TrafficLimit < 0 || n.TrafficMultiplier < 0 || n.ResetDay < 0 || n.ResetDay > 31 {
		fail(w, 400, "invalid node configuration")
		return false
	}
	return true
}
func (s *Server) nodes(w http.ResponseWriter, r *http.Request) {
	if r.Method == "GET" {
		ns, e := s.store.ListNodes()
		for i := range ns {
			s.WS.merge(&ns[i])
		}
		result(w, ns, e)
		return
	}
	n := model.Node{Enabled: true, TrafficMultiplier: 1, ResetDay: 1}
	if !editNode(w, r, &n) {
		return
	}
	n, e := s.store.CreateNode(n)
	if e != nil {
		result(w, nil, e)
		return
	}
	reply(w, 201, n)
}
func (s *Server) node(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	s.gate.Lock()
	defer s.gate.Unlock()
	var entries []model.Inbound
	if r.Method == "PUT" || r.Method == "DELETE" {
		var err error
		entries, err = s.store.DetourEntriesForNode(id)
		if err != nil {
			result(w, nil, err)
			return
		}
	}
	if r.Method == "DELETE" {
		e := s.store.DeleteNode(id)
		if e == nil {
			s.WS.Disconnect(id)
			s.clearOfflineAlert(id)
			s.WS.setLatency(id, model.NodeLatency{})
			s.syncEntries(entries)
		}
		result(w, ok, e)
		return
	}
	n, e := s.store.GetNode(id)
	if e == nil && r.Method == "PUT" {
		if !editNode(w, r, &n) {
			return
		}
		e = s.store.UpdateNode(n)
		if e == nil {
			s.syncEntries(entries)
			if !n.Enabled {
				s.WS.Disconnect(id)
				s.clearOfflineAlert(id)
			}
			n, e = s.store.GetNode(id)
		}
	}
	s.WS.merge(&n)
	result(w, n, e)
}
func (s *Server) reset(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	s.gate.Lock()
	defer s.gate.Unlock()
	if _, e := s.store.ResetToken(id); e != nil {
		result(w, nil, e)
		return
	}
	s.WS.Disconnect(id)
	n, e := s.store.GetNode(id)
	s.WS.merge(&n)
	result(w, n, e)
}

var hostPattern = regexp.MustCompile(`^[a-zA-Z0-9.\[\]:-]+$`)

func (s *Server) install(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	n, e := s.store.GetNode(id)
	if e != nil {
		result(w, nil, e)
		return
	}
	settings, e := s.store.GetAll()
	if e != nil {
		result(w, nil, e)
		return
	}
	url, valid := s.publicURL(w, r, settings)
	if !valid {
		return
	}
	args := "agent --hub-url " + url + " --node-token " + n.Token
	reply(w, 200, model.InstallInfo{HubURL: url, NodeToken: n.Token, BinaryCmd: "nodahub " + args, SystemdCmd: "sudo systemd-run --unit=nodahub-agent --property=Restart=always /usr/local/bin/nodahub " + args, DockerCompose: fmt.Sprintf("services:\n  agent:\n    image: nodahub/nodahub\n    restart: unless-stopped\n    command: %s\n", args)})
}

var publicURLPattern = regexp.MustCompile(`^https?://[a-zA-Z0-9.\[\]:-]+(/[a-zA-Z0-9._~%/-]*)?$`)

var segment = regexp.MustCompile(`^[A-Za-z0-9_-][A-Za-z0-9._-]*$`)

func validateSubPath(path string) error {
	for _, part := range strings.Split(path, "/") {
		switch strings.ToLower(part) {
		case "api", "ws", "assets", "install", "healthz", "login", "nodes", "hosts", "inbounds", "certificates", "users", "templates", "settings", ".well-known", ".", "..":
			return fmt.Errorf("reserved subscription path")
		}
		if !segment.MatchString(part) {
			return fmt.Errorf("invalid subscription path")
		}
	}
	return nil
}

func (s *Server) settings(w http.ResponseWriter, r *http.Request) {
	if r.Method == "GET" {
		m, e := s.store.GetAll()
		result(w, m, e)
		return
	}
	// Omitted fields retain their current values, including a zero retention period.
	var in struct {
		SubPath              *string         `json:"sub_path"`
		HubPublicURL         *string         `json:"hub_public_url"`
		GitHubProxy          *string         `json:"github_proxy"`
		DefaultTheme         *string         `json:"default_theme"`
		TrafficRetentionDays *int            `json:"traffic_retention_days"`
		LatencyTargets       json.RawMessage `json:"latency_targets"`
		Telegram             json.RawMessage `json:"telegram"`
	}
	if !body(w, r, &in) {
		return
	}
	s.settingsMu.Lock()
	defer s.settingsMu.Unlock()
	m, e := s.store.GetAll()
	if e != nil {
		result(w, nil, e)
		return
	}
	if in.SubPath != nil {
		m.SubPath = strings.Trim(*in.SubPath, "/")
		if err := validateSubPath(m.SubPath); err != nil {
			fail(w, 400, err.Error())
			return
		}
	}
	if in.HubPublicURL != nil {
		m.HubPublicURL = *in.HubPublicURL
		// This URL is interpolated into copyable shell and compose commands.
		if m.HubPublicURL != "" && !publicURLPattern.MatchString(m.HubPublicURL) {
			fail(w, 400, "invalid public URL")
			return
		}
	}
	if in.GitHubProxy != nil {
		m.GitHubProxy = *in.GitHubProxy
	}
	if in.TrafficRetentionDays != nil {
		m.TrafficRetentionDays = *in.TrafficRetentionDays
		if m.TrafficRetentionDays < 0 {
			fail(w, 400, "invalid retention period")
			return
		}
	}
	if in.DefaultTheme != nil {
		m.DefaultTheme = *in.DefaultTheme
		switch m.DefaultTheme {
		case "light", "dark", "system":
		default:
			fail(w, 400, "invalid theme")
			return
		}
	}
	var toProbe []int64
	if in.Telegram != nil {
		if string(in.Telegram) == "null" || json.Unmarshal(in.Telegram, &m.Telegram) != nil {
			fail(w, 400, "invalid telegram configuration")
			return
		}
		if err := m.Telegram.Validate(); err != nil {
			fail(w, 400, err.Error())
			return
		}
	}
	if in.LatencyTargets != nil {
		var targets []model.LatencyTarget
		if json.Unmarshal(in.LatencyTargets, &targets) != nil || targets == nil {
			fail(w, 400, "latency_targets must be an array")
			return
		}
		if err := validateLatencyTargets(targets); err != nil {
			fail(w, 400, err.Error())
			return
		}
		m.LatencyTargets = targets
		// Serialize selection changes with the final check of in-flight probes.
		s.gate.Lock()
		defer s.gate.Unlock()
	}
	if e = s.store.SetMany(m); e != nil {
		result(w, nil, e)
		return
	}
	if in.LatencyTargets != nil {
		if nodes, err := s.store.ListNodes(); err == nil {
			for _, n := range nodes {
				if len(resolveNodeTargets(m.LatencyTargets, n)) == 0 {
					_ = s.store.InsertLatencySamples(n.ID, model.NodeLatency{})
					s.WS.setLatency(n.ID, model.NodeLatency{})
				} else if s.WS.online(n.ID) {
					toProbe = append(toProbe, n.ID)
				}
			}
		}
	}
	m, e = s.store.GetAll()
	result(w, m, e)
	for _, id := range toProbe {
		go s.probeInBackground(id)
	}
}
func (s *Server) dashboard(w http.ResponseWriter, r *http.Request) {
	d, e := s.store.DashboardCounts()
	if e == nil {
		d.Nodes, e = s.store.ListNodes()
	}
	now := time.Now()
	expiringBy := now.Add(14 * 24 * time.Hour)
	d.NodesTotal = len(d.Nodes)
	for i := range d.Nodes {
		n := &d.Nodes[i]
		s.WS.merge(n)
		if n.Enabled && n.ExpireAt != nil && n.ExpireAt.After(now) && !n.ExpireAt.After(expiringBy) {
			d.NodesExpiring++
		}
		if n.Online {
			d.NodesOnline++
		}
		d.TotalUpload += n.UploadUsed
		d.TotalDownload += n.DownloadUsed
		d.TotalUpRate += n.UpRate
		d.TotalDownRate += n.DownRate
		d.ActiveConnections += n.ActiveConnections
	}
	result(w, d, e)
}

func (s *Server) publicURL(w http.ResponseWriter, r *http.Request, settings model.SystemSettings) (string, bool) {
	url := strings.TrimRight(settings.HubPublicURL, "/")
	if settings.HubPublicURL != "" && !publicURLPattern.MatchString(settings.HubPublicURL) {
		fail(w, 400, "invalid configured public URL")
		return "", false
	}
	if settings.HubPublicURL == "" {
		scheme, host := "http", r.Host
		if r.TLS != nil {
			scheme = "https"
		}
		if s.cfg.TrustProxy {
			if p := r.Header.Get("X-Forwarded-Proto"); p == "https" || p == "http" {
				scheme = p
			}
			if h := r.Header.Get("X-Forwarded-Host"); h != "" {
				host = h
			}
		}
		if !hostPattern.MatchString(host) {
			fail(w, 400, "invalid host")
			return "", false
		}
		url = scheme + "://" + host
	}
	return url, true
}
