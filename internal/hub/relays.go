package hub

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/nodahub/nodahub/internal/db"
	"github.com/nodahub/nodahub/internal/kernel"
	"github.com/nodahub/nodahub/internal/kernel/spec"
	"github.com/nodahub/nodahub/internal/model"
	"github.com/nodahub/nodahub/internal/sub"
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
		conflict, err := s.store.DetourConflict(entry.ID, r.ID)
		if err != nil {
			return entry, err
		}
		if conflict {
			return entry, fmt.Errorf("%w: entry already has an enabled server detour", errInvalidRelay)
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

func (s *Server) relays(w http.ResponseWriter, req *http.Request) {
	if req.Method == http.MethodGet {
		rows, err := s.store.ListRelays()
		result(w, rows, err)
		return
	}
	s.gate.Lock()
	defer s.gate.Unlock()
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
		if r.Mode == "server_detour" {
			old, err := s.store.GetInbound(r.EntryInboundID)
			if err != nil {
				result(w, nil, err)
				return
			}
			entries = append(entries, old)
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
	if !body(w, req, &r) {
		return
	}
	r.ID = id
	r.Name = strings.TrimSpace(r.Name)
	entry, err := s.validateRelay(r)
	if errors.Is(err, errInvalidRelay) {
		fail(w, 400, err.Error())
		return
	}
	if err != nil {
		result(w, nil, err)
		return
	}
	if r.Mode == "server_detour" {
		entries = append(entries, entry)
	}
	status := http.StatusOK
	if req.Method == http.MethodPost {
		status = http.StatusCreated
		r, err = s.store.CreateRelay(r)
	} else if err = s.store.UpdateRelay(r); err == nil {
		r, err = s.store.GetRelay(id)
	}
	if err != nil {
		result(w, nil, err)
		return
	}
	s.syncEntries(entries)
	reply(w, status, r)
}

// Resolve only live exits. A target may be disabled or cascade-deleted between
// reading the relay list and exporting its credentials.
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
			return s.shareEndpoint(n, in)
		}
	case "external":
		if r.ExitExternalID != nil {
			n, err := s.store.GetExternalNode(*r.ExitExternalID)
			if err != nil || !n.Enabled {
				return sub.Endpoint{}, false, err
			}
			ep, err := sub.ExternalNodeToEndpoint(n)
			return ep, err == nil, err
		}
	}
	return sub.Endpoint{}, false, nil
}

func nodeAvailable(n model.Node, now time.Time) bool {
	return n.Enabled && (n.ExpireAt == nil || n.ExpireAt.After(now)) && (n.TrafficLimit == 0 || n.TrafficUsed < n.TrafficLimit)
}

func (s *Server) relayOutbounds(id int64, kind string) ([]spec.RelayOutbound, error) {
	rows, err := s.store.ListNodeDetours(id, kind)
	if err != nil {
		return nil, err
	}
	var out []spec.RelayOutbound
	for _, r := range rows {
		ep, available, err := s.relayTarget(r)
		if errors.Is(err, sql.ErrNoRows) {
			continue
		}
		if err != nil {
			return nil, err
		}
		if available && spec.SupportsRelay(kind, ep.Protocol, ep.Config.Transport) {
			out = append(out, spec.RelayOutbound{RelayID: r.ID, EntryInboundID: r.EntryInboundID, Target: ep.ProxyEndpoint, Insecure: ep.Insecure})
		}
	}
	return out, nil
}
