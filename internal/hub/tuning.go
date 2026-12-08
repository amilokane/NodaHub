package hub

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/orbishub/orbishub/internal/db"
	"github.com/orbishub/orbishub/internal/kernel/spec"
	"github.com/orbishub/orbishub/internal/model"
	p "github.com/orbishub/orbishub/internal/protocol"
)

type tuningJob struct {
	id              string
	cancelRequested bool // guarded by tuningMu
	confirming      bool // point after which cancel cannot overtake confirm
}

func (s *Server) tuningRoutes(a chi.Router) {
	const base = "/api/nodes/{id}/tuning"
	a.Get(base, s.tuningStatus)
	a.Get(base+"/history", s.tuningHistory)
	a.Post(base, s.tuningStart)
	a.Post(base+"/rollback", s.tuningStart)
	a.Post(base+"/cancel", s.tuningCancel)
	a.Post(base+"/sync-port-hopping", s.tuningSyncPortHopping)
}

func (s *Server) nodePortHopRules(nodeID int64) ([]p.PortHopRule, error) {
	ins, err := s.store.ListInboundsByNode(nodeID)
	if err != nil {
		return nil, err
	}
	rules := []p.PortHopRule{}
	for _, in := range ins {
		if !in.Enabled || in.KernelType != spec.TypeSingbox || in.Protocol != "hysteria2" {
			continue
		}
		var cfg spec.InboundConfig
		if in.ConfigJSON == "" || json.Unmarshal([]byte(in.ConfigJSON), &cfg) != nil {
			continue
		}
		if strings.TrimSpace(cfg.Hy2HopPorts) == "" {
			continue
		}
		_, norm, err := spec.ParsePortHopRanges(cfg.Hy2HopPorts)
		if err != nil || norm == "" {
			continue
		}
		rules = append(rules, p.PortHopRule{
			ListenPort: in.Port,
			PortRanges: strings.Split(norm, ","),
		})
	}
	return rules, nil
}

func (s *Server) syncNodePortHopping(ctx context.Context, nodeID int64) (p.TuningReply, error) {
	n, err := s.store.GetNode(nodeID)
	if err != nil {
		return p.TuningReply{}, err
	}
	q, reason := s.tuningPeer(n)
	if q == nil {
		return p.TuningReply{Error: reason}, errors.New(reason)
	}
	rules, err := s.nodePortHopRules(nodeID)
	if err != nil {
		return p.TuningReply{}, err
	}
	cmdCtx, cancel := context.WithTimeout(ctx, 12*time.Second)
	defer cancel()
	env, err := s.WS.sendToPeer(cmdCtx, q, p.HostTuning, p.TuningRequest{
		Action:   "sync_port_hopping",
		PortHops: rules,
	})
	var response p.TuningReply
	if err != nil {
		return response, err
	}
	if env.Type != p.HostTuningAck || json.Unmarshal(env.Payload, &response) != nil {
		return response, errors.New("invalid tuning acknowledgment")
	}
	return response, nil
}

func (s *Server) syncNodePortHoppingAsync(nodeID int64, onlyIfConfigured bool) {
	s.goBackground(func() {
		if onlyIfConfigured {
			rules, err := s.nodePortHopRules(nodeID)
			if err != nil || len(rules) == 0 {
				return
			}
		}
		if _, err := s.syncNodePortHopping(context.Background(), nodeID); err != nil {
			log.Printf("sync port hopping for node %d: %v", nodeID, err)
		}
	})
}

func (s *Server) tuningSyncPortHopping(w http.ResponseWriter, r *http.Request) {
	n, ok := s.tuningNode(w, r)
	if !ok {
		return
	}
	resp, err := s.syncNodePortHopping(r.Context(), n.ID)
	if err != nil {
		fail(w, http.StatusBadGateway, err.Error())
		return
	}
	if !resp.OK {
		fail(w, http.StatusBadGateway, resp.Error)
		return
	}
	reply(w, http.StatusOK, resp.Status)
}

func (s *Server) tuningNode(w http.ResponseWriter, r *http.Request) (model.Node, bool) {
	w.Header().Set("Cache-Control", "no-store")
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil || id <= 0 {
		fail(w, 400, "invalid node id")
		return model.Node{}, false
	}
	node, err := s.store.GetNode(id)
	if err != nil {
		result(w, nil, err)
		return node, false
	}
	return node, true
}

func (s *Server) tuningHistory(w http.ResponseWriter, r *http.Request) {
	node, ok := s.tuningNode(w, r)
	if !ok {
		return
	}
	ops, err := s.store.TuningHistory(node.ID)
	result(w, ops, err)
}

func (s *Server) tuningPeer(n model.Node) (*peer, string) {
	if !n.Enabled {
		return nil, "node_disabled"
	}
	s.WS.mu.Lock()
	defer s.WS.mu.Unlock()
	q := s.WS.peers[n.ID]
	if q == nil {
		return nil, "node_offline"
	}
	if !q.hello || !q.supportsTuning {
		return nil, "agent_upgrade_required"
	}
	return q, ""
}

// The browser may submit only a zero-input operation. No command line, path,
// destination, or sysctl field is forwarded from an HTTP request.
func emptyTuningInput(w http.ResponseWriter, r *http.Request) bool {
	data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 1024))
	var params map[string]json.RawMessage
	valid := err == nil && (len(strings.TrimSpace(string(data))) == 0 || json.Unmarshal(data, &params) == nil && params != nil && len(params) == 0)
	if !valid {
		fail(w, 400, "tuning takes no parameters")
		return false
	}
	return true
}

func (s *Server) tuningStatus(w http.ResponseWriter, r *http.Request) {
	epoch := s.restoreEpoch.Load()
	n, ok := s.tuningNode(w, r)
	if !ok {
		return
	}
	q, reason := s.tuningPeer(n)
	state := p.TuningStatus{Reason: reason}
	if q != nil {
		reply, err := s.tuningCommand(r.Context(), q, "status", "")
		if err != nil {
			state.Reason = "agent_unavailable"
		} else if !reply.OK {
			state.Reason = reply.Error
		} else {
			state = reply.Status
		}
	}
	recent, err := s.store.LatestTuning(n.ID)
	if err == nil {
		if state.Current != nil && state.Current.ID == recent.ID && tuningFinished(state.Current.State) {
			s.recordTuning(epoch, n.ID, recent.TuningOperation, *state.Current)
		}
		// A queued request may not yet exist on the Agent. Keep it visible
		// until that operation appears or the Hub records its outcome.
		if state.Current == nil || state.Current.ID != recent.ID && tuningPending(recent.State) {
			state.Current = &recent.TuningOperation
		}
	} else if !errors.Is(err, sql.ErrNoRows) {
		result(w, nil, err)
		return
	}
	reply(w, 200, state)
}

func (s *Server) tuningStart(w http.ResponseWriter, r *http.Request) {
	if !emptyTuningInput(w, r) {
		return
	}
	// A restore may reuse a node ID. Bind both the audit entry and the
	// selected peer to the same generation of the node.
	s.gate.Lock()
	defer s.gate.Unlock()
	n, ok := s.tuningNode(w, r)
	if !ok {
		return
	}
	action := "apply"
	if strings.HasSuffix(r.URL.Path, "/rollback") {
		action = "rollback"
	}
	id := r.Header.Get("Idempotency-Key")
	if id == "" {
		id = uuid.NewString()
	} else {
		parsed, err := uuid.Parse(id)
		if err != nil || parsed == uuid.Nil {
			fail(w, 400, "invalid idempotency key")
			return
		}
		id = parsed.String()
	}
	// Serialize admission with inserting a worker. Do not hold this mutex
	// over a WebSocket round trip.
	s.tuningMu.Lock()
	defer s.tuningMu.Unlock()
	if r.Header.Get("Idempotency-Key") != "" {
		previous, err := s.store.TuningByID(n.ID, id)
		if err == nil {
			if previous.Action != action {
				fail(w, 409, db.ErrTuningIDConflict.Error())
				return
			}
			replyTuningJob(w, previous)
			return
		}
		if !errors.Is(err, sql.ErrNoRows) {
			result(w, nil, err)
			return
		}
	}
	q, reason := s.tuningPeer(n)
	if q == nil {
		fail(w, 409, reason)
		return
	}
	actor := r.Context().Value(adminKey{}).(model.Admin)
	op, created, err := s.store.CreateTuning(n.ID, p.TuningOperation{ID: id, Action: action, State: "queued", StartedAt: time.Now().Unix()}, actor.Username)
	if errors.Is(err, db.ErrTuningIDConflict) || errors.Is(err, db.ErrTuningBusy) {
		fail(w, 409, err.Error())
		return
	}
	if err != nil {
		result(w, nil, err)
		return
	}
	if created {
		job := &tuningJob{id: op.ID}
		s.tuningJobs[n.ID] = job
		go s.runTuning(s.restoreEpoch.Load(), n.ID, q, op.TuningOperation, job)
	}
	replyTuningJob(w, op)
}

func replyTuningJob(w http.ResponseWriter, op db.TuningRecord) {
	code := http.StatusAccepted
	if !tuningPending(op.State) {
		code = http.StatusOK
	}
	reply(w, code, op)
}

func (s *Server) tuningCancel(w http.ResponseWriter, r *http.Request) {
	s.gate.Lock()
	defer s.gate.Unlock()
	n, ok := s.tuningNode(w, r)
	if !ok || !emptyTuningInput(w, r) {
		return
	}
	s.tuningMu.Lock()
	defer s.tuningMu.Unlock()
	last, err := s.store.LatestTuning(n.ID)
	if errors.Is(err, sql.ErrNoRows) {
		fail(w, 409, "no active operation")
		return
	}
	if err != nil {
		result(w, nil, err)
		return
	}
	job := s.tuningJobs[n.ID]
	if job == nil || job.id != last.ID || job.confirming || last.Action != "apply" || !tuningPending(last.State) {
		fail(w, 409, "operation is no longer cancellable")
		return
	}
	job.cancelRequested = true
	reply(w, 202, last)
}

func (s *Server) tuningCommand(ctx context.Context, q *peer, action, id string) (p.TuningReply, error) {
	ctx, cancel := context.WithTimeout(ctx, 12*time.Second)
	defer cancel()
	env, err := s.WS.sendToPeer(ctx, q, p.HostTuning, p.TuningRequest{Action: action, OperationID: id})
	var response p.TuningReply
	if err != nil {
		return response, err
	}
	if env.Type != p.HostTuningAck || json.Unmarshal(env.Payload, &response) != nil {
		return response, errors.New("invalid tuning acknowledgment")
	}
	return response, nil
}

func tuningPending(state string) bool {
	return state == "queued" || state == "running" || state == "awaiting_confirm"
}
func tuningFinished(state string) bool {
	switch state {
	case "applied", "rolled_back", "unchanged", "failed", "cancelled":
		return true
	default:
		return false
	}
}

func (s *Server) recordTuning(epoch uint64, node int64, original, update p.TuningOperation) {
	s.gate.Lock()
	defer s.gate.Unlock()
	if s.restoreEpoch.Load() != epoch {
		return
	}
	if original.ID != update.ID || original.Action != update.Action {
		return
	}
	update.StartedAt = original.StartedAt
	if !tuningPending(update.State) {
		update.FinishedAt = time.Now().Unix()
	}
	if err := s.store.UpdateTuning(node, update); err != nil {
		log.Printf("record tuning %s: %v", original.ID, err)
	}
}

func (s *Server) runTuning(epoch uint64, node int64, q *peer, op p.TuningOperation, job *tuningJob) {
	defer func() {
		s.tuningMu.Lock()
		if s.tuningJobs[node] == job {
			delete(s.tuningJobs, node)
		}
		s.tuningMu.Unlock()
		if replacement := s.WS.currentPeer(node); replacement != nil && (replacement != q || op.State == "unconfirmed") {
			s.reconcileTuning(node, replacement)
		}
	}()
	state := func(status, msg string) { op.State = status; op.Message = msg; s.recordTuning(epoch, node, op, op) }
	s.tuningMu.Lock()
	cancelled := job.cancelRequested
	s.tuningMu.Unlock()
	if cancelled {
		state("cancelled", "cancelled before application")
		return
	}
	state("running", "")
	response, err := s.tuningCommand(context.Background(), q, op.Action, op.ID)
	if err != nil {
		state("unconfirmed", err.Error())
		return
	}
	if !response.OK {
		if current := response.Status.Current; current != nil && current.ID == op.ID && current.Action == op.Action {
			if tuningFinished(current.State) {
				s.recordTuning(epoch, node, op, *current)
			} else {
				op.Changes = current.Changes
				state("unconfirmed", response.Error)
			}
		} else {
			state("failed", response.Error)
		}
		return
	}
	report := response.Status.Current
	if report == nil || report.ID != op.ID || report.Action != op.Action {
		state("unconfirmed", "operation ID or action mismatch")
		return
	}
	if tuningFinished(report.State) {
		s.recordTuning(epoch, node, op, *report)
		return
	}
	if report.State != "awaiting_confirm" {
		state("unconfirmed", "unexpected operation state")
		return
	}
	op.Changes = report.Changes
	state("awaiting_confirm", report.Message)

	// A new request/response after provisional application verifies connectivity
	// over the same authenticated peer. Reconnects must never confirm an old lease.
	response, err = s.tuningCommand(context.Background(), q, "status", "")
	if err != nil || !response.OK || s.WS.currentPeer(node) != q {
		state("unconfirmed", "could not verify the original session; local rollback pending")
		return
	}
	report = response.Status.Current
	if report == nil || report.ID != op.ID || report.Action != op.Action {
		state("unconfirmed", "verification returned a different operation")
		return
	}
	if tuningFinished(report.State) {
		s.recordTuning(epoch, node, op, *report)
		return
	}
	if report.State != "awaiting_confirm" {
		state("unconfirmed", "host did not verify provisional settings")
		return
	}
	s.tuningMu.Lock()
	action := "confirm"
	if job.cancelRequested {
		action = "cancel"
	}
	job.confirming = true
	s.tuningMu.Unlock()
	response, err = s.tuningCommand(context.Background(), q, action, op.ID)
	if err != nil || !response.OK {
		if err == nil && response.Status.Current != nil && response.Status.Current.ID == op.ID && response.Status.Current.Action == op.Action && tuningFinished(response.Status.Current.State) {
			s.recordTuning(epoch, node, op, *response.Status.Current)
			return
		}
		state("unconfirmed", "final host confirmation unavailable")
		return
	}
	report = response.Status.Current
	if report == nil || report.ID != op.ID || report.Action != op.Action || !tuningFinished(report.State) {
		state("unconfirmed", "unexpected final host status")
		return
	}
	s.recordTuning(epoch, node, op, *report)
}

// On restart/reconnect read the durable result; never replay an interrupted
// mutation or send confirm on a replacement session.
func (s *Server) reconcileTuning(node int64, q *peer) {
	epoch := s.restoreEpoch.Load()
	s.tuningMu.Lock()
	last, err := s.store.LatestTuning(node)
	running := s.tuningJobs[node] != nil
	s.tuningMu.Unlock()
	if running || err != nil || (!tuningPending(last.State) && last.State != "unconfirmed") {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	for {
		res, err := s.tuningCommand(ctx, q, "status", "")
		if s.WS.currentPeer(node) != q {
			return
		}
		report := res.Status.Current
		matches := err == nil && res.OK && report != nil && report.ID == last.ID && report.Action == last.Action
		if matches && tuningFinished(report.State) {
			s.recordTuning(epoch, node, last.TuningOperation, *report)
			return
		}
		last.State = "unconfirmed"
		last.Message = "waiting for a verified local result after reconnection"
		s.recordTuning(epoch, node, last.TuningOperation, last.TuningOperation)
		if !matches || !tuningPending(report.State) {
			return
		}
		// A reconnected node can still be waiting for its watchdog. Observe
		// the local rollback even when no administrator has the panel open.
		select {
		case <-ctx.Done():
			return
		case <-q.done:
			return
		case <-time.After(5 * time.Second):
		}
	}
}
