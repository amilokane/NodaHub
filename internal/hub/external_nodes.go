package hub

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/nodahub/nodahub/internal/kernel/spec"
	"github.com/nodahub/nodahub/internal/model"
	"github.com/nodahub/nodahub/internal/notify"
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
		URL           string   `json:"url"`
		Content       string   `json:"content"`
		UserAgent     string   `json:"user_agent"`
		Tags          []string `json:"tags"`
		FilterInfo    *bool    `json:"filter_info"`
		ForceInsecure bool     `json:"force_insecure"`
	}
	if !body(w, r, &input) {
		return
	}
	subURL := strings.TrimSpace(input.URL)
	content := strings.TrimSpace(input.Content)
	if subURL == "" && isSingleHTTPURL(content) {
		subURL = content
		content = ""
	}
	var nodes []model.ExternalNode
	var errs []string
	if subURL != "" {
		var err error
		nodes, errs, err = fetchAndParseSubscription(r.Context(), subURL, strings.TrimSpace(input.UserAgent))
		if err != nil {
			fail(w, http.StatusBadRequest, err.Error())
			return
		}
		if len(nodes) == 0 && len(errs) == 0 {
			fail(w, http.StatusBadRequest, "no supported proxy nodes found in subscription")
			return
		}
	} else {
		if content == "" {
			fail(w, 400, "content or url is required")
			return
		}
		nodes, errs = sub.ParseExternalImport(content)
	}
	filterInfo := input.FilterInfo == nil || *input.FilterInfo
	filteredCount := 0
	if filterInfo {
		kept := make([]model.ExternalNode, 0, len(nodes))
		for _, n := range nodes {
			if sub.IsAirportInfoNode(n.Name) {
				filteredCount++
				continue
			}
			kept = append(kept, n)
		}
		nodes = kept
	}
	if input.ForceInsecure {
		sub.ApplyForceInsecure(nodes)
	}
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
	reply(w, http.StatusOK, map[string]any{"imported": imported, "errors": errs, "filtered_info": filteredCount})
}

func isSingleHTTPURL(raw string) bool {
	if raw == "" || strings.ContainsAny(raw, "\r\n \t") {
		return false
	}
	u, err := url.Parse(raw)
	return err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Hostname() != ""
}

func fetchAndParseSubscription(ctx context.Context, rawURL, userAgent string) ([]model.ExternalNode, []string, error) {
	u, err := url.Parse(rawURL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" || u.User != nil {
		return nil, nil, errors.New("invalid subscription URL (expected http:// or https://)")
	}
	host := strings.ToLower(strings.TrimSuffix(u.Hostname(), "."))
	if host == "localhost" || strings.HasSuffix(host, ".localhost") || strings.HasSuffix(host, ".local") || strings.HasSuffix(host, ".internal") {
		return nil, nil, errors.New("subscription URL must target a public host")
	}
	client := notify.SafeHTTPClient()
	client.Timeout = 20 * time.Second
	client.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		if len(via) >= 10 {
			return errors.New("too many redirects")
		}
		if req.URL.Scheme != "http" && req.URL.Scheme != "https" {
			return errors.New("unsupported redirect scheme")
		}
		return nil
	}
	agents := []string{userAgent}
	if userAgent == "" {
		// Try Clash Meta UA first (rich YAML metadata), then fall back to v2rayN UA (Base64 URI list).
		agents = []string{"clash-verge/v2.0.0", "v2rayN/6.60"}
	}
	var lastNodes []model.ExternalNode
	var lastErrs []string
	var lastErr error
	for _, ua := range agents {
		bodyBytes, err := fetchSubscriptionBody(ctx, client, rawURL, ua)
		if err != nil {
			lastErr = err
			continue
		}
		nodes, errs := sub.ParseExternalImport(string(bodyBytes))
		if len(nodes) > 0 {
			return nodes, errs, nil
		}
		lastNodes, lastErrs = nodes, errs
	}
	if lastErr != nil && len(lastNodes) == 0 && len(lastErrs) == 0 {
		return nil, nil, fmt.Errorf("failed to fetch subscription: %w", lastErr)
	}
	return lastNodes, lastErrs, nil
}

func fetchSubscriptionBody(ctx context.Context, client *http.Client, rawURL, ua string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, err
	}
	if ua != "" {
		req.Header.Set("User-Agent", ua)
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("subscription server returned HTTP %d", resp.StatusCode)
	}
	const maxSubBytes = 8 << 20
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxSubBytes+1))
	if err != nil {
		return nil, err
	}
	if len(data) > maxSubBytes {
		return nil, errors.New("subscription response exceeds 8 MiB limit")
	}
	return data, nil
}
