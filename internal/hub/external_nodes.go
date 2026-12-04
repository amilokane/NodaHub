package hub

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/nodahub/nodahub/internal/kernel/spec"
	"github.com/nodahub/nodahub/internal/model"
	"github.com/nodahub/nodahub/internal/sub"
)

func editExternalNode(raw json.RawMessage, n model.ExternalNode) (model.ExternalNode, error) {
	var change struct {
		RawURI *string `json:"raw_uri"`
	}
	if string(raw) == "null" || json.Unmarshal(raw, &change) != nil {
		return n, errors.New("expected an external node object")
	}
	if change.RawURI != nil && *change.RawURI != "" && *change.RawURI != n.RawURI {
		nodes, errs := sub.ParseExternalURIs(*change.RawURI)
		if len(errs) > 0 || len(nodes) != 1 {
			return n, errors.New("raw_uri must contain one valid proxy URI")
		}
		ep := nodes[0]
		n.Name, n.Protocol, n.Host, n.Port, n.ConfigJSON = ep.Name, ep.Protocol, ep.Host, ep.Port, ep.ConfigJSON
	}
	// Explicit fields override the URI, including when an editor resubmits an
	// unchanged original link alongside edits to the decoded configuration.
	input := struct {
		*model.ExternalNode
		Config json.RawMessage `json:"config_json"`
	}{ExternalNode: &n}
	if err := json.Unmarshal(raw, &input); err != nil {
		return n, errors.New("invalid external node fields")
	}
	if input.Config != nil {
		n.ConfigJSON = string(input.Config)
		if input.Config[0] == '"' {
			if err := json.Unmarshal(input.Config, &n.ConfigJSON); err != nil {
				return n, err
			}
		}
	}
	n.Name = strings.TrimSpace(n.Name)
	if n.Name == "" {
		return n, errors.New("external node name is required")
	}
	if !strings.HasPrefix(strings.TrimSpace(n.ConfigJSON), "{") {
		return n, errors.New("config_json must contain a JSON object")
	}
	return n, nil
}

func (s *Server) externalNodes(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodGet {
		nodes, err := s.store.ListExternalNodes()
		result(w, nodes, err)
		return
	}
	var raw json.RawMessage
	if r.Method != http.MethodDelete && !body(w, r, &raw) {
		return
	}
	s.gate.Lock()
	defer s.gate.Unlock()
	id, _ := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	n := model.ExternalNode{Enabled: true}
	var entries []model.Inbound
	if r.Method != http.MethodPost {
		var err error
		n, err = s.store.GetExternalNode(id)
		if err == nil {
			entries, err = s.store.DetourEntriesForExternal(id)
		}
		if err != nil {
			result(w, nil, err)
			return
		}
	}
	if r.Method == http.MethodDelete {
		err := s.store.DeleteExternalNode(id)
		if err == nil {
			s.syncEntries(entries)
		}
		result(w, ok, err)
		return
	}
	n, err := editExternalNode(raw, n)
	if err != nil {
		fail(w, 400, err.Error())
		return
	}
	ep, err := sub.ExternalNodeToEndpoint(n)
	if err != nil {
		fail(w, 400, err.Error())
		return
	}
	n.ID = id
	if r.Method == http.MethodPost {
		n, err = s.store.CreateExternalNode(n)
		if err != nil {
			result(w, nil, err)
			return
		}
		reply(w, http.StatusCreated, n)
		return
	}
	if n.Enabled {
		for _, in := range entries {
			if !spec.SupportsRelay(in.KernelType, ep.Protocol, ep.Config.Transport) {
				fail(w, 400, incompatibleExit(in.KernelType, ep.Protocol, ep.Config.Transport).Error())
				return
			}
		}
	}
	if err = s.store.UpdateExternalNode(n); err == nil {
		s.syncEntries(entries)
		n, err = s.store.GetExternalNode(id)
	}
	result(w, n, err)
}

func (s *Server) importExternalNodes(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Content string   `json:"content"`
		Tags    []string `json:"tags"`
	}
	if !body(w, r, &input) {
		return
	}
	if strings.TrimSpace(input.Content) == "" {
		fail(w, 400, "content is empty")
		return
	}
	nodes, errs := sub.ParseExternalURIs(input.Content)
	for i := range nodes {
		nodes[i].Tags = input.Tags
	}
	s.gate.Lock()
	defer s.gate.Unlock()
	imported, err := s.store.CreateExternalNodes(nodes)
	if err != nil {
		result(w, nil, err)
		return
	}
	reply(w, http.StatusOK, map[string]any{"imported": imported, "errors": errs})
}
