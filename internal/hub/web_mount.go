package hub

import (
	"bytes"
	"html"
	"io/fs"
	"net/http"
	"net/url"
	"strings"
	"time"
	"unicode"
)

func validPublicURL(raw string) bool {
	if raw == "" {
		return true
	}
	u, err := url.Parse(raw)
	if err != nil || !publicURLPattern.MatchString(raw) || u.Hostname() == "" {
		return false
	}
	// A base href must stay on the current origin and have the same path
	// boundaries in the browser, the reverse proxy and Go's HTTP router.
	for segment := range strings.SplitSeq(u.EscapedPath(), "/") {
		decoded, err := url.PathUnescape(segment)
		if err != nil || decoded == "." || decoded == ".." || strings.ContainsAny(decoded, "/\\") || strings.ContainsFunc(decoded, unicode.IsControl) {
			return false
		}
	}
	return !strings.Contains(u.Path, "//")
}

func (s *Server) setWebMount(raw string) {
	if !validPublicURL(raw) {
		s.webMount.Store(nil)
		return
	}
	u, _ := url.Parse(raw)
	if strings.Trim(u.Path, "/") == "" {
		s.webMount.Store(nil)
		return
	}
	u.Path = strings.TrimSuffix(u.Path, "/")
	u.RawPath = strings.TrimSuffix(u.RawPath, "/")
	s.webMount.Store(u)
}

func (s *Server) withWebMount(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mount := s.webMount.Load()
		// A proxy can strip the mount before forwarding or pass it through.
		if mount != nil && (r.URL.Path == mount.Path || strings.HasPrefix(r.URL.Path, mount.Path+"/")) {
			r = r.Clone(r.Context())
			escaped := r.URL.EscapedPath()
			r.URL.Path = strings.TrimPrefix(r.URL.Path, mount.Path)
			r.URL.RawPath = ""
			if rest, ok := strings.CutPrefix(escaped, mount.EscapedPath()); ok {
				r.URL.RawPath = rest
			}
			if r.URL.Path == "" {
				r.URL.Path = "/"
			}
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) serveIndex(w http.ResponseWriter, r *http.Request, files fs.FS) {
	index, err := fs.ReadFile(files, "index.html")
	if err != nil {
		http.NotFound(w, r)
		return
	}
	base := "./"
	if mount := s.webMount.Load(); mount != nil {
		base = mount.EscapedPath() + "/"
	} else if depth := strings.Count(strings.TrimPrefix(r.URL.EscapedPath(), "/"), "/"); depth > 0 {
		// A stripping reverse proxy can serve the console before the operator
		// has set hub_public_url. Resolve assets against the visible mount.
		base = strings.Repeat("../", depth)
	}
	index = bytes.Replace(index, []byte(`<base href="/">`), []byte(`<base href="`+html.EscapeString(base)+`">`), 1)
	if w.Header().Get("Cache-Control") == "" {
		w.Header().Set("Cache-Control", "no-cache")
	}
	http.ServeContent(w, r, "index.html", time.Time{}, bytes.NewReader(index))
}
