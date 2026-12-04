package hub

import (
	"database/sql"
	"errors"
	"fmt"
	"io/fs"
	"mime"
	"net"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/nodahub/nodahub/internal/model"
	"github.com/nodahub/nodahub/internal/sub"
)

func prefersHTML(accept string) bool {
	html, other := -1.0, 0.0
	for _, part := range strings.Split(accept, ",") {
		typ, params, e := mime.ParseMediaType(part)
		if e != nil {
			continue
		}
		q := 1.0
		if raw, ok := params["q"]; ok {
			q, e = strconv.ParseFloat(raw, 64)
			if e != nil || q < 0 || q > 1 {
				continue
			}
		}
		switch typ {
		case "text/html":
			html = max(html, q)
		case "text/plain", "application/json", "text/yaml", "application/yaml", "text/*", "application/*", "*/*":
			other = max(other, q)
		}
	}
	return html > 0 && html >= other
}
func (s *Server) dynamicSubscription(w http.ResponseWriter, r *http.Request, webFS fs.FS) bool {
	if r.Method != "GET" || strings.HasPrefix(r.URL.Path, "/api/") {
		return false
	}
	path := strings.TrimPrefix(r.URL.Path, "/")
	last := strings.LastIndexByte(path, '/')
	if last < 0 || last == len(path)-1 {
		return false
	}
	dir, token := path[:last], path[last+1:]
	settings, e := s.store.GetAll()
	if e != nil {
		result(w, nil, e)
		return true
	}
	if dir != settings.SubPath {
		return false
	}
	q := r.URL.Query()
	w.Header().Add("Vary", "User-Agent, Accept")
	w.Header().Set("Cache-Control", "private, no-store")
	if prefersHTML(r.Header.Get("Accept")) && !q.Has("format") && q.Get("raw") != "1" && q.Get("download") != "1" {
		if webFS == nil {
			http.NotFound(w, r)
		} else {
			http.ServeFileFS(w, r, webFS, "index.html")
		}
		return true
	}
	s.subscription(w, r, token, settings, false)
	return true
}
func (s *Server) publicSubscription(w http.ResponseWriter, r *http.Request) {
	settings, e := s.store.GetAll()
	if e != nil {
		result(w, nil, e)
		return
	}
	s.subscription(w, r, chi.URLParam(r, "token"), settings, true)
}
func (s *Server) endpoints(u model.User, now time.Time) ([]sub.Endpoint, error) {
	if u.Status(now.Unix()) != "active" {
		return []sub.Endpoint{}, nil
	}
	ns, e := s.store.ListNodes()
	if e != nil {
		return nil, e
	}
	for i := range ns {
		s.WS.merge(&ns[i])
	}
	ins, e := s.store.ListAllInbounds()
	if e != nil {
		return nil, e
	}
	exts, e := s.store.ListExternalNodes()
	if e != nil {
		return nil, e
	}
	relays, e := s.store.ListRelays()
	if e != nil {
		return nil, e
	}
	return sub.ExportAll(u, ns, ins, exts, relays, now)
}

var unsafeFilename = regexp.MustCompile(`[^A-Za-z0-9_-]+`)

func (s *Server) subscriptionClientIP(r *http.Request) string {
	if s.cfg.TrustProxy {
		for _, line := range r.Header.Values("X-Forwarded-For") {
			for _, part := range strings.Split(line, ",") {
				if ip := net.ParseIP(strings.TrimSpace(part)); ip != nil {
					return ip.String()
				}
			}
		}
		if ip := net.ParseIP(strings.TrimSpace(r.Header.Get("X-Real-IP"))); ip != nil {
			return ip.String()
		}
	}
	if host, _, err := net.SplitHostPort(r.RemoteAddr); err == nil {
		return host
	}
	return r.RemoteAddr
}

func (s *Server) recordSubPull(r *http.Request, u model.User, format string, count int) error {
	ua := r.UserAgent()
	if len(ua) > 256 {
		ua = ua[:256]
	}
	ua = strings.ToValidUTF8(ua, "")
	return s.store.RecordSubPull(model.SubPullLog{
		UserID: u.ID, ClientIP: s.subscriptionClientIP(r), UserAgent: ua,
		Format: format, EndpointCount: count, PulledAt: time.Now().Unix(),
	}, u.SubToken)
}

func (s *Server) subscription(w http.ResponseWriter, r *http.Request, token string, settings model.SystemSettings, portal bool) {
	w.Header().Set("Cache-Control", "private, no-store")
	u, e := s.store.UserByToken(token)
	if e != nil {
		result(w, nil, e)
		return
	}
	now := time.Now()
	status := u.Status(now.Unix())
	if !portal && status == "disabled" {
		fail(w, 403, "subscription disabled")
		return
	}
	eps, e := s.endpoints(u, now)
	if e != nil {
		result(w, nil, e)
		return
	}
	if portal {
		base, ok := s.publicURL(w, r, settings)
		if !ok {
			return
		}
		link := base + "/" + settings.SubPath + "/" + u.SubToken
		urls := map[string]string{"auto": link}
		for _, f := range []string{"mihomo", "singbox", "uri", "base64"} {
			urls[f] = link + "?format=" + f
		}
		out := []map[string]any{}
		for _, ep := range eps {
			tags := ep.Node.Tags
			if tags == nil {
				tags = []string{}
			}
			out = append(out, map[string]any{"name": ep.Name, "node_name": ep.Node.Name, "tags": tags, "kernel_type": ep.KernelType, "protocol": ep.Protocol, "transport": ep.Config.Transport, "security": ep.Config.Security, "online": ep.Node.Online, "uri": ep.URI(), "source": ep.Source, "dialer_proxy": ep.DialerProxy})
		}
		if err := s.recordSubPull(r, u, "portal", len(out)); err != nil {
			result(w, nil, err)
			return
		}
		reply(w, 200, map[string]any{"username": u.Username, "status": status, "upload_used": u.UploadUsed, "download_used": u.DownloadUsed, "traffic_used": u.TrafficUsed, "traffic_limit": u.TrafficLimit, "reset_day": u.ResetDay, "expire_at": u.ExpireAt, "sub_url": link, "urls": urls, "endpoints": out})
		return
	}
	f := sub.DetectFormat(r.UserAgent(), r.URL.Query().Get("format"))
	var tmpl string
	if f == "singbox" || f == "mihomo" {
		t, e := s.store.DefaultTemplate(f)
		if e != nil && !errors.Is(e, sql.ErrNoRows) {
			result(w, nil, e)
			return
		}
		tmpl = t.Content
	}
	b, count, e := sub.RenderWithCount(f, eps, tmpl)
	if e != nil {
		result(w, nil, e)
		return
	}
	if err := s.recordSubPull(r, u, f, count); err != nil {
		result(w, nil, err)
		return
	}
	suffix, typ := ".txt", "text/plain; charset=utf-8"
	switch f {
	case "singbox":
		suffix, typ = ".json", "application/json"
	case "mihomo":
		suffix, typ = ".yaml", "application/yaml"
	}
	h := w.Header()
	h.Set("Content-Type", typ)
	h.Set("Subscription-Userinfo", fmt.Sprintf("upload=%d; download=%d; total=%d; expire=%d", u.UploadUsed, u.DownloadUsed, u.TrafficLimit, u.ExpireAt))
	h.Set("Profile-Update-Interval", "24")
	h.Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": unsafeFilename.ReplaceAllString(u.Username, "_") + suffix}))
	w.Write(b)
}
