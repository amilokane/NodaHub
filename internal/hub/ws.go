package hub

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/google/uuid"
	"github.com/gorilla/websocket"
	"github.com/nodahub/nodahub/internal/model"
	p "github.com/nodahub/nodahub/internal/protocol"
	"net/http"
	"slices"
	"sync"
	"time"
)

type peer struct {
	c       *websocket.Conn
	write   sync.Mutex
	done    chan struct{}
	pending map[string]chan p.Envelope
	metrics p.HeartbeatPayload
	hello   bool
}
type WSManager struct {
	mu           sync.Mutex
	peers        map[int64]*peer
	latency      map[int64]model.NodeLatency
	onDisconnect func(int64) // called with mu held
}

func (m *WSManager) online(id int64) bool {
	return m.currentPeer(id) != nil
}

func (m *WSManager) currentPeer(id int64) *peer {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.peers[id]
}

func (m *WSManager) setLatency(id int64, res model.NodeLatency) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if len(res.Points) == 0 {
		delete(m.latency, id)
		return
	}
	res.Points = slices.Clone(res.Points)
	m.latency[id] = res
}

func (m *WSManager) drop(id int64, q *peer) {
	if q != nil && m.peers[id] == q {
		delete(m.peers, id)
		close(q.done)
		q.c.Close()
	}
}
func (m *WSManager) disconnect(id int64, q *peer) {
	if q != nil && m.peers[id] == q {
		m.drop(id, q)
		if m.onDisconnect != nil {
			m.onDisconnect(id)
		}
	}
}

func (m *WSManager) Disconnect(id int64) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.disconnect(id, m.peers[id])
}
func (m *WSManager) Close() {
	m.mu.Lock()
	defer m.mu.Unlock()
	for id, q := range m.peers {
		m.drop(id, q)
	}
}
func (m *WSManager) SendCommand(ctx context.Context, id int64, t string, v any) (p.Envelope, error) {
	return m.sendToPeer(ctx, m.currentPeer(id), t, v)
}

// Bind a command to the session for which its configuration was prepared.
// A reconnect after restore may belong to another node with the same ID.
func (m *WSManager) sendToPeer(ctx context.Context, q *peer, t string, v any) (p.Envelope, error) {
	if q == nil {
		return p.Envelope{}, errors.New("offline")
	}
	rid := uuid.NewString()
	env, e := p.NewEnvelope(t, rid, v)
	if e != nil {
		return p.Envelope{}, e
	}
	ch := make(chan p.Envelope, 1)
	m.mu.Lock()
	q.pending[rid] = ch
	m.mu.Unlock()
	defer func() { m.mu.Lock(); delete(q.pending, rid); m.mu.Unlock() }()
	q.write.Lock()
	deadline := time.Now().Add(5 * time.Second)
	if d, ok := ctx.Deadline(); ok && d.Before(deadline) {
		deadline = d
	}
	q.c.SetWriteDeadline(deadline)
	e = q.c.WriteJSON(env)
	q.write.Unlock()
	if e != nil {
		return p.Envelope{}, e
	}
	select {
	case r := <-ch:
		return r, nil
	case <-ctx.Done():
		return p.Envelope{}, ctx.Err()
	case <-q.done:
		return p.Envelope{}, errors.New("disconnected")
	}
}
func (m *WSManager) merge(n *model.Node) {
	m.mu.Lock()
	defer m.mu.Unlock()
	n.Latency = nil
	if latest, ok := m.latency[n.ID]; ok {
		latest.Points = slices.Clone(latest.Points)
		n.Latency = &latest
	}
	if q := m.peers[n.ID]; q != nil {
		h := q.metrics
		n.Online = true
		n.CPUPercent = h.CPUPercent
		n.MemTotal = h.MemTotal
		n.MemUsed = h.MemUsed
		n.DiskUsed = h.DiskUsed
		n.DiskTotal = h.DiskTotal
		n.ActiveConnections = h.ActiveConnections
		n.UpRate = h.UpRate
		n.DownRate = h.DownRate
		n.UptimeSec = h.UptimeSec
	}
}
func (s *Server) gateway(w http.ResponseWriter, r *http.Request) {
	n, e := s.store.GetByToken(bearer(r))
	if e != nil || !n.Enabled {
		fail(w, 401, "invalid node credentials")
		return
	}
	up := websocket.Upgrader{HandshakeTimeout: 5 * time.Second, Error: func(w http.ResponseWriter, r *http.Request, status int, e error) {
		fail(w, status, "websocket upgrade failed")
	}}
	c, e := up.Upgrade(w, r, nil)
	if e != nil {
		return
	}
	q := &peer{c: c, done: make(chan struct{}), pending: map[string]chan p.Envelope{}}
	s.gate.Lock()
	current, e := s.store.GetNode(n.ID)
	if e != nil || !current.Enabled || current.Token != n.Token {
		s.gate.Unlock()
		c.Close()
		return
	}
	m := s.WS
	m.mu.Lock()
	m.drop(n.ID, m.peers[n.ID])
	m.peers[n.ID] = q
	m.mu.Unlock()
	s.gate.Unlock()
	defer func() {
		m.mu.Lock()
		defer m.mu.Unlock()
		m.disconnect(n.ID, q)
	}()
	c.SetReadLimit(1 << 20)
	for {
		var env p.Envelope
		if e = c.SetReadDeadline(time.Now().Add(45 * time.Second)); e != nil {
			return
		}
		if e = c.ReadJSON(&env); e != nil {
			return
		}
		if !s.receive(n.ID, q, env) {
			return
		}
	}
}
func (s *Server) receive(id int64, q *peer, env p.Envelope) bool {
	// A restore can reuse a node ID with different credentials. Finish each
	// write from an authenticated peer before replacing those rows.
	switch env.Type {
	case p.Hello, p.Heartbeat, p.TrafficReport:
		s.gate.Lock()
		defer s.gate.Unlock()
	}
	m := s.WS
	var kernels map[string]p.KernelRuntimeInfo
	var os, arch, version string
	var metrics *p.HeartbeatPayload
	var firstHello bool
	switch env.Type {
	case p.Hello:
		var h p.HelloPayload
		if json.Unmarshal(env.Payload, &h) != nil {
			return false
		}
		os, arch, version, kernels = h.OS, h.Arch, h.AgentVersion, h.Kernels
	case p.Heartbeat:
		var h p.HeartbeatPayload
		if json.Unmarshal(env.Payload, &h) != nil {
			return false
		}
		metrics = &h
		kernels = h.Kernels
	}
	m.mu.Lock()
	if m.peers[id] != q {
		m.mu.Unlock()
		return false
	}
	switch env.Type {
	case p.Heartbeat:
		q.metrics = *metrics
	case p.Hello:
		firstHello = !q.hello
		q.hello = true
		if firstHello {
			s.hostHelloLocked(id)
		}
	case p.TrafficReport:
		m.mu.Unlock()
		return s.traffic(id, env.Payload)
	case p.CommandAck, p.ConfigAck, p.LogsAck, p.ProbeLatencyAck, p.Pong:
		if ch := q.pending[env.RequestID]; ch != nil {
			select {
			case ch <- env:
			default:
			}
		}
		m.mu.Unlock()
		return true
	default:
		m.mu.Unlock()
		return true
	}
	m.mu.Unlock()
	if s.store.UpdateLastSeenAndMeta(id, os, arch, version) != nil {
		return false
	}
	for t, k := range kernels {
		if s.store.UpsertKernel(id, model.NodeKernel{KernelType: t, Installed: k.Installed, Running: k.Running, Version: k.Version, ConfigHash: k.ConfigHash, Status: k.Status, LastError: k.LastError}) != nil {
			return false
		}
	}
	if env.Type == p.Hello {
		go s.reconcile(id, kernels)
	}
	if firstHello {
		go s.probeInBackground(id)
	}
	return true
}
