package hub

import (
	"context"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/nodahub/nodahub/internal/db"
	"github.com/nodahub/nodahub/internal/model"
	p "github.com/nodahub/nodahub/internal/protocol"
	"net/http"
	"strconv"
	"strings"
	"time"
)

type editUser struct {
	Username     string             `json:"username"`
	Enabled      bool               `json:"enabled"`
	TrafficLimit int64              `json:"traffic_limit"`
	ResetDay     int                `json:"reset_day"`
	ExpireAt     int64              `json:"expire_at"`
	Policy       model.AccessPolicy `json:"policy"`
	Remark       string             `json:"remark"`
}

func (s *Server) userRoutes(a chi.Router) {
	a.Get("/api/users", func(w http.ResponseWriter, r *http.Request) { v, e := s.store.ListUsers(); result(w, v, e) })
	a.Post("/api/users", s.user)
	a.Get("/api/users/{id}", s.user)
	a.Put("/api/users/{id}", s.user)
	a.Delete("/api/users/{id}", s.user)
	a.Post("/api/users/{id}/reset-token", s.user)
	a.Post("/api/users/{id}/reset-traffic", s.user)
}
func (s *Server) userPullLogs(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil || id < 1 {
		fail(w, http.StatusNotFound, "user not found")
		return
	}
	q := r.URL.Query()
	period := q.Get("range")
	window := 24 * time.Hour
	switch period {
	case "":
		period = "24h"
	case "24h":
	case "7d":
		window *= 7
	default:
		fail(w, http.StatusBadRequest, "range must be 24h or 7d")
		return
	}
	limit := 100
	if raw := q.Get("limit"); raw != "" {
		limit, err = strconv.Atoi(raw)
		if err != nil || limit < 1 {
			fail(w, http.StatusBadRequest, "limit must be a positive integer")
			return
		}
		limit = min(limit, 500)
	}
	history, err := s.store.SubPullHistory(id, time.Now().Add(-window).Unix(), limit)
	history.Range = period
	result(w, history, err)
}

func (s *Server) user(w http.ResponseWriter, r *http.Request) {
	u := model.User{Enabled: true, ResetDay: 1}
	var e error
	raw := chi.URLParam(r, "id")
	if raw != "" {
		id, _ := strconv.ParseInt(raw, 10, 64)
		u, e = s.store.GetUser(id)
		if e != nil {
			result(w, nil, e)
			return
		}
	}
	old := u
	code := 200
	switch {
	case r.Method == "GET":
		reply(w, 200, u)
		return
	case r.Method == "DELETE":
		e = s.store.DeleteUser(u.ID)
		if e == nil {
			go s.syncUser(old, model.User{}, true)
		}
		result(w, ok, e)
		return
	case strings.HasSuffix(r.URL.Path, "/reset-token"):
		e = s.store.ResetUserToken(u.ID)
		if e == nil {
			u, e = s.store.GetUser(u.ID)
		}
		result(w, u, e)
		return
	case strings.HasSuffix(r.URL.Path, "/reset-traffic"):
		e = s.store.ResetUserTraffic(u.ID)
		if e == nil {
			u, e = s.store.GetUser(u.ID)
		}
	default:
		req := editUser{Username: u.Username, Enabled: u.Enabled, TrafficLimit: u.TrafficLimit, ResetDay: u.ResetDay, ExpireAt: u.ExpireAt, Policy: u.Policy, Remark: u.Remark}
		if u.ID == 0 {
			create := struct {
				editUser
				UUID     string `json:"uuid"`
				Password string `json:"password"`
			}{editUser: req}
			if !body(w, r, &create) {
				return
			}
			req, u.UUID, u.Password = create.editUser, create.UUID, create.Password
		} else if !body(w, r, &req) {
			return
		}
		u.Username, u.Enabled, u.TrafficLimit = req.Username, req.Enabled, req.TrafficLimit
		u.ResetDay, u.ExpireAt, u.Policy, u.Remark = req.ResetDay, req.ExpireAt, req.Policy, req.Remark
		if strings.TrimSpace(u.Username) == "" || u.ResetDay < 0 || u.ResetDay > 31 || u.TrafficLimit < 0 || u.ExpireAt < 0 || u.Policy.Mode != "" && u.Policy.Mode != "all" && u.Policy.Mode != "filtered" {
			fail(w, 400, "invalid user or policy")
			return
		}
		if u.UUID != "" {
			if _, err := uuid.Parse(u.UUID); err != nil {
				fail(w, 400, "invalid uuid")
				return
			}
		}
		if u.ID == 0 {
			code = 201
		} else if u.Password == "" || u.UUID == "" {
			fail(w, 400, "missing credentials")
			return
		}
		u, e = s.store.SaveUser(u)
	}
	if e != nil {
		result(w, nil, e)
		return
	}
	go s.syncUser(old, u, u.Status(time.Now().Unix()) != "active" || old.Username != u.Username)
	reply(w, code, u)
}
func (s *Server) syncUser(old, next model.User, kick bool) {
	ns, e := s.store.ListNodes()
	if e != nil {
		return
	}
	// A managed exit can start serving a different user's credential when a
	// grant changes. Refresh its entry even if the user cannot access the entry.
	relays, e := s.store.ListRelays()
	if e != nil {
		return
	}
	entriesByExit := make(map[int64][]int64)
	for _, r := range relays {
		if r.Enabled && r.Mode == "server_detour" && r.ExitInboundID != nil {
			entriesByExit[*r.ExitInboundID] = append(entriesByExit[*r.ExitInboundID], r.EntryInboundID)
		}
	}
	refs := map[db.NodeKernelRef]bool{}
	changedEntries := map[int64]bool{}
	for _, n := range ns {
		ins, e := s.store.ListInboundsByNode(n.ID)
		if e != nil {
			continue
		}
		for _, i := range ins {
			if i.Enabled && (old.ID != 0 && model.PolicyAllows(old.Policy, n, i) || next.ID != 0 && model.PolicyAllows(next.Policy, n, i)) {
				refs[db.NodeKernelRef{NodeID: n.ID, KernelType: i.KernelType}] = true
				for _, id := range entriesByExit[i.ID] {
					changedEntries[id] = true
				}
			}
		}
	}
	for id := range changedEntries {
		if in, err := s.store.GetInbound(id); err == nil && in.Enabled {
			ref := db.NodeKernelRef{NodeID: in.NodeID, KernelType: in.KernelType}
			if _, touched := refs[ref]; !touched {
				refs[ref] = false
			}
		}
	}
	for ref, servesUser := range refs {
		if servesUser && kick && old.ID != 0 && ref.KernelType == "singbox" {
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			s.WS.SendCommand(ctx, ref.NodeID, p.KickUser, p.KickUserPayload{Identifiers: []string{old.Username}})
			cancel()
		}
		s.backgroundSync(ref.NodeID, ref.KernelType)
	}
}
