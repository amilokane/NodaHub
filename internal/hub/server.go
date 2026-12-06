package hub

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"github.com/go-chi/chi/v5"
	"github.com/nodahub/nodahub/internal/acme"
	"github.com/nodahub/nodahub/internal/config"
	"github.com/nodahub/nodahub/internal/crypto"
	"github.com/nodahub/nodahub/internal/db"
	"github.com/nodahub/nodahub/internal/model"
	"github.com/nodahub/nodahub/internal/version"
	"io"
	"io/fs"
	"log"
	"net/http"
	"net/url"
	"path"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

type Server struct {
	http.Handler
	webMount              atomic.Pointer[url.URL]
	cfg                   config.HubConfig
	store                 *db.Store
	WS                    *WSManager
	gate                  sync.Mutex
	restoreEpoch          atomic.Uint64 // advanced under gate after a restore commits
	issuer                acme.Issuer
	certificateOps        nodeProbeLock
	certMu                sync.Mutex
	settingsMu            sync.Mutex
	inboundMu             sync.Mutex
	syncLocks             [32]sync.Mutex
	latencyProbes         nodeProbeLock
	routeProbes           nodeProbeLock
	classifier            *routeClassifier
	tuningMu              sync.Mutex
	tuningJobs            map[int64]*tuningJob
	notificationClient    *http.Client
	notificationsInFlight sync.Map
	offlineGrace          time.Duration
	offline               map[int64]*offlineAlert // protected by WS.mu
}

func BootstrapAdmin(cfg config.HubConfig, s *db.Store) (generated bool, err error) {
	n, e := s.AdminCount()
	if e != nil || n > 0 {
		return false, e
	}
	p := cfg.AdminPass
	if p == "" {
		generated = true
		p = crypto.RandomHex(8)
	}
	h, e := crypto.HashPassword(p)
	if e != nil {
		return false, e
	}
	_, e = s.CreateAdmin(cfg.AdminUser, h)
	if e == nil && generated {
		log.Printf("Bootstrap administrator %s password: %s (change after login)", cfg.AdminUser, p)
	}
	return generated, e
}
func reply(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}
func fail(w http.ResponseWriter, status int, msg string) {
	reply(w, status, map[string]string{"error": msg})
}
func result(w http.ResponseWriter, v any, e error) {
	if errors.Is(e, sql.ErrNoRows) {
		fail(w, 404, "not found")
	} else if e != nil {
		log.Printf("request failed: %v", e)
		fail(w, 500, "internal server error")
	} else {
		reply(w, 200, v)
	}
}

var ok = map[string]string{"status": "ok"}

func body(w http.ResponseWriter, r *http.Request, v any) bool {
	d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20))
	if d.Decode(v) != nil || d.Decode(new(any)) != io.EOF {
		fail(w, 400, "invalid JSON")
		return false
	}
	return true
}
func bearer(r *http.Request) string {
	scheme, t, _ := strings.Cut(r.Header.Get("Authorization"), " ")
	if strings.EqualFold(scheme, "Bearer") {
		return t
	}
	return ""
}

type adminKey struct{}
type restoreEpochKey struct{}

func (s *Server) auth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Authentication itself reads SQLite and may wait behind a restore.
		epoch := s.restoreEpoch.Load()
		c, e := crypto.ParseJWT(s.cfg.JWTSecret, bearer(r))
		if e != nil || s.cfg.JWTSecret == "" {
			fail(w, 401, "unauthorized")
			return
		}
		a, e := s.store.AdminByID(c.AdminID)
		if e != nil || c.Session != crypto.PasswordSession(s.cfg.JWTSecret, a.PasswordHash) {
			fail(w, 401, "unauthorized")
			return
		}
		ctx := context.WithValue(r.Context(), restoreEpochKey{}, epoch)
		next.ServeHTTP(w, r.WithContext(context.WithValue(ctx, adminKey{}, a)))
	})
}
func NewServer(cfg config.HubConfig, store *db.Store, webFS fs.FS) *Server {
	r := chi.NewRouter()
	latest, err := store.LatestLatencyByNode()
	if err != nil {
		log.Printf("restore node latency: %v", err)
		latest = make(map[int64]model.NodeLatency)
	}
	routes, err := store.ListNodeRoutes()
	if err != nil {
		log.Printf("restore node routes: %v", err)
		routes = make(map[int64]model.NodeRoute)
	}
	s := &Server{Handler: r, cfg: cfg, store: store, classifier: newRouteClassifier(nil),
		WS: &WSManager{peers: map[int64]*peer{}, retired: map[string]*peer{}, latency: latest, routes: routes}}
	s.tuningJobs = make(map[int64]*tuningJob)
	if settings, err := store.GetAll(); err != nil {
		log.Printf("load public URL: %v", err)
	} else {
		s.setWebMount(settings.HubPublicURL)
	}
	if err := store.InterruptTuning(); err != nil {
		log.Printf("recover tuning history: %v", err)
	}
	s.offlineGrace = 30 * time.Second
	s.offline = make(map[int64]*offlineAlert)
	s.WS.onDisconnect = s.scheduleOfflineLocked
	r.Use(func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			o := r.Header.Get("Origin")
			for _, allow := range cfg.CORSOrigins {
				if o != "" && o == strings.TrimSpace(allow) {
					w.Header().Add("Vary", "Origin")
					w.Header().Set("Access-Control-Allow-Origin", o)
					w.Header().Set("Access-Control-Allow-Headers", "Authorization, Content-Type, Idempotency-Key")
					w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, PATCH, DELETE, OPTIONS")
					if r.Method == "OPTIONS" {
						w.WriteHeader(204)
						return
					}
					break
				}
			}
			next.ServeHTTP(w, r)
		})
	})
	r.Get("/healthz", func(w http.ResponseWriter, r *http.Request) {
		reply(w, 200, map[string]string{"status": "ok", "version": version.Version})
	})
	issuer := new(acme.LegoIssuer)
	s.issuer = issuer
	r.Get("/.well-known/acme-challenge/{token}", issuer.ServeHTTP)
	r.Get("/ws/agent", s.gateway)
	r.Post("/api/auth/login", s.login)
	a := r.With(s.auth)
	s.tuningRoutes(a)
	s.kernelRoutes(a)
	a.Put("/api/nodes/{id}/routing", s.nodeRouting)
	a.Get("/api/external-nodes", s.externalNodes)
	a.Post("/api/external-nodes", s.externalNodes)
	a.Post("/api/external-nodes/import", s.importExternalNodes)
	a.Put("/api/external-nodes/{id}", s.externalNodes)
	a.Delete("/api/external-nodes/{id}", s.externalNodes)
	a.Get("/api/relays", s.relays)
	a.Post("/api/relays", s.relays)
	a.Put("/api/relays/{id}", s.relays)
	a.Delete("/api/relays/{id}", s.relays)
	s.certRoutes(a)
	s.userRoutes(a)
	a.Get("/api/users/{id}/pull-logs", s.userPullLogs)
	s.templateRoutes(a)
	r.Get("/api/public/sub/{token}", s.publicSubscription)
	a.Get("/api/traffic/summary", s.summary)
	a.Get("/api/auth/me", func(w http.ResponseWriter, r *http.Request) { reply(w, 200, r.Context().Value(adminKey{})) })
	a.Put("/api/auth/password", s.password)
	a.Get("/api/dashboard", s.dashboard)
	a.Get("/api/nodes", s.nodes)
	a.Post("/api/nodes", s.nodes)
	for _, method := range []string{"GET", "PUT", "DELETE"} {
		a.MethodFunc(method, "/api/nodes/{id}", s.node)
	}
	a.Post("/api/nodes/{id}/reset-token", s.reset)
	a.Post("/api/nodes/{id}/probe", s.probeNow)
	a.Get("/api/nodes/{id}/route", s.getNodeRoute)
	a.Post("/api/nodes/{id}/route/probe", s.probeNodeRoute)
	a.Put("/api/nodes/{id}/latency-targets", s.nodeLatencyTargets)
	a.Get("/api/nodes/{id}/latency/history", s.latencyHistory)
	a.Get("/api/nodes/{id}/install", s.install)
	a.Get("/api/settings", s.settings)
	a.Put("/api/settings", s.settings)
	a.Post("/api/notifications/test", s.testNotification)
	a.Get("/api/notifications/logs", s.notificationLogs)
	a.Get("/api/backup/export", s.exportBackup)
	a.Post("/api/backup/restore", s.restoreBackup)
	r.MethodNotAllowed(func(w http.ResponseWriter, r *http.Request) { fail(w, 405, "method not allowed") })
	if webFS != nil {
		assets := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			name := strings.TrimPrefix(r.URL.Path, "/")
			if !fs.ValidPath(name) {
				http.NotFound(w, r)
				return
			}
			http.ServeFileFS(w, r, webFS, name)
		})
		r.Get("/assets/*", assets)
		r.Head("/assets/*", assets)
	}
	r.NotFound(func(w http.ResponseWriter, r *http.Request) {
		if s.dynamicSubscription(w, r, webFS) {
			return
		}
		if webFS == nil || r.URL.Path == "/api" || strings.HasPrefix(r.URL.Path, "/api/") || r.Method != "GET" && r.Method != "HEAD" {
			fail(w, 404, "not found")
			return
		}
		name := strings.TrimPrefix(path.Clean(r.URL.Path), "/")
		if st, e := fs.Stat(webFS, name); e != nil || !st.Mode().IsRegular() {
			name = "index.html"
		}
		if name == "index.html" {
			s.serveIndex(w, r, webFS)
			return
		}
		http.ServeFileFS(w, r, webFS, name)
	})
	s.Handler = s.withWebMount(r)
	return s
}
func (s *Server) login(w http.ResponseWriter, r *http.Request) {
	var in struct{ Username, Password string }
	if !body(w, r, &in) {
		return
	}
	a, e := s.store.AdminByUsername(in.Username)
	if e != nil || !crypto.CheckPassword(a.PasswordHash, in.Password) {
		fail(w, 401, "invalid credentials")
		return
	}
	t, e := crypto.IssueJWT(s.cfg.JWTSecret, a.ID, a.Username, crypto.PasswordSession(s.cfg.JWTSecret, a.PasswordHash), 24*time.Hour)
	result(w, map[string]any{"token": t, "admin": a}, e)
}
func (s *Server) password(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Current string `json:"current_password"`
		New     string `json:"new_password"`
	}
	if !body(w, r, &in) {
		return
	}
	a := r.Context().Value(adminKey{}).(model.Admin)
	if !crypto.CheckPassword(a.PasswordHash, in.Current) {
		fail(w, 400, "current password is incorrect")
		return
	}
	if len(in.New) < 8 || len(in.New) > 72 {
		fail(w, 400, "password must be 8 to 72 bytes")
		return
	}
	h, e := crypto.HashPassword(in.New)
	if e == nil {
		e = s.store.UpdatePassword(a.ID, a.PasswordHash, h)
	}
	if e != nil {
		result(w, nil, e)
		return
	}
	t, e := crypto.IssueJWT(s.cfg.JWTSecret, a.ID, a.Username, crypto.PasswordSession(s.cfg.JWTSecret, h), 24*time.Hour)
	result(w, map[string]string{"status": "ok", "token": t}, e)
}
