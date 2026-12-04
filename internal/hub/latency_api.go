package hub

import (
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/nodahub/nodahub/internal/model"
)

func (s *Server) probeNow(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if !s.WS.online(id) {
		if _, err := s.store.GetNode(id); err != nil {
			result(w, nil, err)
			return
		}
		fail(w, http.StatusBadGateway, "node is offline")
		return
	}
	res, err := s.ProbeNode(r.Context(), id)
	if errors.Is(err, errProbeAgent) {
		fail(w, http.StatusBadGateway, err.Error())
		return
	}
	result(w, res, err)
}

func (s *Server) nodeLatencyTargets(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	var in struct {
		Custom *bool    `json:"custom"`
		Points []string `json:"points"`
	}
	if !body(w, r, &in) {
		return
	}
	if in.Custom == nil || (*in.Custom && in.Points == nil) {
		fail(w, 400, "provide custom and a points array for custom selections")
		return
	}
	s.gate.Lock()
	defer s.gate.Unlock()
	node, err := s.store.GetNode(id)
	if err != nil {
		result(w, nil, err)
		return
	}
	settings, err := s.store.GetAll()
	if err != nil {
		result(w, nil, err)
		return
	}
	node.LatencyTargets = nil
	if *in.Custom {
		available := make(map[string]bool, len(settings.LatencyTargets))
		for _, pt := range settings.LatencyTargets {
			available[pt.Name] = true
		}
		for _, name := range in.Points {
			if !available[name] {
				fail(w, 400, "unknown or duplicate latency point")
				return
			}
			delete(available, name)
		}
		node.LatencyTargets = &model.NodeLatencyTargets{Points: in.Points}
	}
	clearLatest := len(resolveNodeTargets(settings.LatencyTargets, node)) == 0
	if err = s.store.SetNodeLatencyTargets(id, node.LatencyTargets, clearLatest); err != nil {
		result(w, nil, err)
		return
	}
	if clearLatest {
		s.WS.setLatency(id, model.NodeLatency{})
	}
	node, err = s.store.GetNode(id)
	if err == nil {
		s.WS.merge(&node)
		if node.Online && !clearLatest {
			go s.probeInBackground(id)
		}
	}
	result(w, node, err)
}

func (s *Server) latencyHistory(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	period := r.URL.Query().Get("range")
	duration := 24 * time.Hour
	switch period {
	case "", "24h":
		period = "24h"
	case "7d":
		duration *= 7
	default:
		fail(w, 400, "range must be 24h or 7d")
		return
	}
	if _, err := s.store.GetNode(id); err != nil {
		result(w, nil, err)
		return
	}
	samples, err := s.store.QueryLatencyHistory(id, time.Now().Add(-duration).Unix())
	if err != nil {
		result(w, nil, err)
		return
	}
	type point struct {
		TS        int64   `json:"ts"`
		OK        bool    `json:"ok"`
		LatencyMs int64   `json:"latency_ms"`
		LossPct   float64 `json:"loss_pct"`
	}
	type series struct {
		Name   string  `json:"name"`
		Points []point `json:"points"`
	}
	seriesByName := make(map[string]int)
	seriesList := []series{}
	for _, row := range samples {
		i, found := seriesByName[row.TargetName]
		if !found {
			i = len(seriesList)
			seriesByName[row.TargetName] = i
			seriesList = append(seriesList, series{Name: row.TargetName})
		}
		seriesList[i].Points = append(seriesList[i].Points, point{row.SampledAt, row.OK, row.LatencyMs, row.LossPct})
	}
	reply(w, 200, map[string]any{"node_id": id, "range": period, "series": seriesList})
}
