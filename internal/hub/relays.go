package hub

import (
	"crypto/hmac"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/orbishub/orbishub/internal/db"
	"github.com/orbishub/orbishub/internal/kernel"
	"github.com/orbishub/orbishub/internal/kernel/spec"
	"github.com/orbishub/orbishub/internal/model"
	"github.com/orbishub/orbishub/internal/sub"
)

var errInvalidRelay = errors.New("invalid relay")

func incompatibleExit(kind, protocol, transport string) error {
	return fmt.Errorf("%w: %s cannot dial %s with transport %s", errInvalidRelay, kind, protocol, transport)
}

func relayReferenceError(err error, name string) error {
	if errors.Is(err, sql.ErrNoRows) {
		return fmt.Errorf("%w: %s does not exist", errInvalidRelay, name)
	}
	return err
}

func (s *Server) validateRelay(r model.Relay) (model.Inbound, error) {
	var entry model.Inbound
	if r.Name == "" || (r.Mode != "client_chain" && r.Mode != "server_detour") {
		return entry, fmt.Errorf("%w: provide a name and valid mode", errInvalidRelay)
	}
	entry, err := s.store.GetInbound(r.EntryInboundID)
	if err != nil {
		return entry, relayReferenceError(err, "entry inbound")
	}
	if r.ID != 0 && !r.Enabled && r.Mode == "server_detour" && r.ExitInboundID == nil && r.ExitExternalID == nil && (r.ExitType == "inbound" || r.ExitType == "external") {
		// An administrator can explicitly disable a detour after its exit was deleted.
		return entry, nil
	}
	var protocol, transport string
	switch r.ExitType {
	case "inbound":
		if r.ExitInboundID == nil || r.ExitExternalID != nil || *r.ExitInboundID == entry.ID {
			return entry, fmt.Errorf("%w: select a different inbound as the only exit", errInvalidRelay)
		}
		in, err := s.store.GetInbound(*r.ExitInboundID)
		if err != nil {
			return entry, relayReferenceError(err, "exit inbound")
		}
		var cfg kernel.InboundConfig
		if in.ConfigJSON != "" {
			if err := json.Unmarshal([]byte(in.ConfigJSON), &cfg); err != nil {
				return entry, err
			}
		}
		protocol, transport = in.Protocol, cfg.Transport
	case "external":
		if r.ExitExternalID == nil || r.ExitInboundID != nil {
			return entry, fmt.Errorf("%w: select an external node as the only exit", errInvalidRelay)
		}
		n, err := s.store.GetExternalNode(*r.ExitExternalID)
		if err != nil {
			return entry, relayReferenceError(err, "external exit")
		}
		target, err := sub.ExternalNodeToEndpoint(n)
		if err != nil {
			return entry, fmt.Errorf("%w: unusable external exit: %v", errInvalidRelay, err)
		}
		protocol, transport = target.Protocol, target.Config.Transport
	default:
		return entry, fmt.Errorf("%w: unknown exit type", errInvalidRelay)
	}
	if r.Mode == "server_detour" && r.Enabled {
		if !spec.SupportsRelay(entry.KernelType, protocol, transport) {
			return entry, incompatibleExit(entry.KernelType, protocol, transport)
		}
	}
	return entry, nil
}

func (s *Server) syncEntries(entries []model.Inbound) {
	seen := make(map[db.NodeKernelRef]bool)
	for _, in := range entries {
		ref := db.NodeKernelRef{NodeID: in.NodeID, KernelType: in.KernelType}
		if !seen[ref] {
			seen[ref] = true
			go s.backgroundSync(in.NodeID, in.KernelType)
		}
	}
}

func (s *Server) relaySyncEntries(r model.Relay) ([]model.Inbound, error) {
	if !r.Enabled {
		return nil, nil
	}
	var entries []model.Inbound
	if r.Mode == "server_detour" {
		entry, err := s.store.GetInbound(r.EntryInboundID)
		if err != nil {
			return nil, err
		}
		entries = append(entries, entry)
	}
	if r.ExitInboundID == nil {
		return entries, nil
	}
	exit, err := s.store.GetInbound(*r.ExitInboundID)
	if err != nil {
		return nil, err
	}
	if r.Mode == "server_detour" {
		entries = append(entries, exit)
	}
	// A trusted entry grants source access to this destination node, including
	// a second managed kernel even if the relay references only one inbound.
	node, err := s.store.GetNode(exit.NodeID)
	if err != nil {
		return nil, err
	}
	if node.Routing != nil && (node.Routing.BlockCNInbound || node.Routing.RelayWhitelistOnly) {
		filtered, err := s.store.ListInboundsByNode(exit.NodeID)
		if err != nil {
			return nil, err
		}
		entries = append(entries, filtered...)
	}
	return entries, nil
}

func (s *Server) relays(w http.ResponseWriter, req *http.Request) {
	if req.Method == http.MethodGet {
		rows, err := s.store.ListRelays()
		result(w, rows, err)
		return
	}
	var patch json.RawMessage
	if req.Method != http.MethodDelete && !body(w, req, &patch) {
		return
	}
	s.gate.Lock()
	defer s.gate.Unlock()
	if !s.requestEpochCurrent(w, req) {
		return
	}
	s.inboundMu.Lock()
	defer s.inboundMu.Unlock()
	id, _ := strconv.ParseInt(chi.URLParam(req, "id"), 10, 64)
	r := model.Relay{Enabled: true, Mode: "client_chain"}
	var entries []model.Inbound
	if req.Method != http.MethodPost {
		var err error
		r, err = s.store.GetRelay(id)
		if err != nil {
			result(w, nil, err)
			return
		}
		entries, err = s.relaySyncEntries(r)
		if err != nil {
			result(w, nil, err)
			return
		}
	}
	if req.Method == http.MethodDelete {
		err := s.store.DeleteRelay(id)
		if err == nil {
			s.syncEntries(entries)
		}
		result(w, ok, err)
		return
	}
	if err := json.Unmarshal(patch, &r); err != nil {
		fail(w, http.StatusBadRequest, "invalid relay fields")
		return
	}
	r.ID = id
	r.Name = strings.TrimSpace(r.Name)
	_, err := s.validateRelay(r)
	if errors.Is(err, errInvalidRelay) {
		fail(w, 400, err.Error())
		return
	}
	if err != nil {
		result(w, nil, err)
		return
	}
	updated, err := s.relaySyncEntries(r)
	if err != nil {
		result(w, nil, err)
		return
	}
	entries = append(entries, updated...)
	status := http.StatusOK
	if req.Method == http.MethodPost {
		status = http.StatusCreated
		r, err = s.store.CreateRelay(r)
	} else if err = s.store.UpdateRelay(r); err == nil {
		r, err = s.store.GetRelay(id)
	}
	if errors.Is(err, db.ErrDetourGraph) {
		fail(w, http.StatusBadRequest, err.Error())
		return
	}
	if err != nil {
		result(w, nil, err)
		return
	}
	s.syncEntries(entries)
	reply(w, status, r)
}

// Invalid legacy configurations and unavailable exits have no dialable target.
func (s *Server) relayTarget(r model.Relay) (sub.Endpoint, bool, error) {
	switch r.ExitType {
	case "inbound":
		if r.ExitInboundID != nil {
			in, err := s.store.GetInbound(*r.ExitInboundID)
			if err != nil || !in.Enabled {
				return sub.Endpoint{}, false, err
			}
			n, err := s.store.GetNode(in.NodeID)
			if err != nil || !nodeAvailable(n, time.Now()) {
				return sub.Endpoint{}, false, err
			}
			a, ok := kernel.Default.Get(in.KernelType)
			if !ok {
				return sub.Endpoint{}, false, nil
			}
			ctx := kernel.ExportContext{Node: n, Inbounds: []model.Inbound{in}, Users: map[int64][]model.User{in.ID: {s.relayUser(r)}}}
			eps, err := a.ExportEndpoints(ctx)
			if err != nil || len(eps) == 0 {
				return sub.Endpoint{}, false, nil
			}
			return sub.Endpoint{ProxyEndpoint: eps[0], Node: n, KernelType: in.KernelType, Source: "managed"}, true, nil
		}
	case "external":
		if r.ExitExternalID != nil {
			n, err := s.store.GetExternalNode(*r.ExitExternalID)
			if err != nil || !n.Enabled {
				return sub.Endpoint{}, false, err
			}
			ep, err := sub.ExternalNodeToEndpoint(n)
			return ep, err == nil, nil
		}
	}
	return sub.Endpoint{}, false, nil
}

func nodeAvailable(n model.Node, now time.Time) bool {
	return n.Enabled && (n.ExpireAt == nil || n.ExpireAt.After(now)) && (n.TrafficLimit == 0 || n.TrafficUsed < n.TrafficLimit)
}

// Both ends derive the same private credential. Moving a relay to a different
// exit gives it a different identity, even when IDs are reused after restore.
func (s *Server) relayUser(r model.Relay) model.User {
	mac := hmac.New(sha256.New, []byte(s.cfg.JWTSecret))
	fmt.Fprintf(mac, "orbishub/relay/v1/%d/%d/%d", r.ID, *r.ExitInboundID, r.CreatedAt.UnixNano())
	sum := mac.Sum(nil)
	var id uuid.UUID
	copy(id[:], sum)
	id[6] = id[6]&0x0f | 0x40
	id[8] = id[8]&0x3f | 0x80
	return model.User{Username: "@orbishub-relay:" + id.String(), UUID: id.String(), Password: base64.RawURLEncoding.EncodeToString(sum[16:])}
}

func (s *Server) relayOutbounds(id int64, kind string) ([]spec.RelayOutbound, error) {
	rows, err := s.store.ListNodeDetours(id, kind)
	if err != nil {
		return nil, err
	}
	var out []spec.RelayOutbound
	for _, r := range rows {
		ep, available, err := s.relayTarget(r)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return nil, err
		}
		out = append(out, spec.RelayOutbound{RelayID: r.ID, EntryInboundID: r.EntryInboundID, Reject: !available, Target: ep.ProxyEndpoint, Insecure: ep.Insecure})
	}
	return out, nil
}
