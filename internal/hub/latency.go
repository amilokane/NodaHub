package hub

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"slices"
	"time"

	"github.com/nodahub/nodahub/internal/model"
	p "github.com/nodahub/nodahub/internal/protocol"
)

var errProbeAgent = errors.New("latency probe failed")

func resolveNodeTargets(pool []model.LatencyTarget, node model.Node) []p.ProbeTarget {
	targets := make([]p.ProbeTarget, 0, len(pool))
	for _, point := range pool {
		selected := point.Enabled
		if node.LatencyTargets != nil {
			selected = slices.Contains(node.LatencyTargets.Points, point.Name)
		}
		if selected {
			targets = append(targets, p.ProbeTarget{Name: point.Name, Host: point.Host, Port: point.Port})
		}
	}
	return targets
}

func (s *Server) probeTargets(id int64) ([]p.ProbeTarget, error) {
	node, err := s.store.GetNode(id)
	if err != nil {
		return nil, err
	}
	settings, err := s.store.GetAll()
	if err != nil {
		return nil, err
	}
	return resolveNodeTargets(settings.LatencyTargets, node), nil
}

// Serialize probes for one node. Waiting callers can cancel and other nodes
// can run independently. Only active probes occupy entries in the map.
func (s *Server) acquireProbe(ctx context.Context, id int64) (func(), error) {
	for ctx.Err() == nil {
		s.probeMu.Lock()
		done := s.probing[id]
		if done == nil {
			done = make(chan struct{})
			s.probing[id] = done
			s.probeMu.Unlock()
			return func() {
				s.probeMu.Lock()
				delete(s.probing, id)
				close(done)
				s.probeMu.Unlock()
			}, nil
		}
		s.probeMu.Unlock()
		select {
		case <-done:
		case <-ctx.Done():
		}
	}
	return nil, ctx.Err()
}

func (s *Server) ProbeNode(ctx context.Context, id int64) (model.NodeLatency, error) {
	ctx, cancel := context.WithTimeout(ctx, 25*time.Second)
	defer cancel()
	release, err := s.acquireProbe(ctx, id)
	if err != nil {
		return model.NodeLatency{}, fmt.Errorf("%w: %w", errProbeAgent, err)
	}
	defer release()

	epoch := s.restoreEpoch.Load()
	session := s.WS.currentPeer(id)
	targets, err := s.probeTargets(id)
	for err == nil {
		res := model.NodeLatency{Points: []model.LatencyPointResult{}}
		if len(targets) != 0 {
			res, err = s.requestLatency(ctx, session, targets)
			if err != nil {
				break
			}
		}
		targets, err = s.saveLatencyIfCurrent(id, targets, res, epoch)
		if err == nil && targets == nil {
			return res, nil
		}
	}
	return model.NodeLatency{}, err
}

// If an administrator changes the targets during the network round trip,
// return the new selection for a retry. A nil selection means the result was saved.
func (s *Server) saveLatencyIfCurrent(id int64, targets []p.ProbeTarget, res model.NodeLatency, epoch uint64) ([]p.ProbeTarget, error) {
	s.gate.Lock()
	defer s.gate.Unlock()
	if s.restoreEpoch.Load() != epoch {
		return nil, fmt.Errorf("%w: database restored during probe", errProbeAgent)
	}
	node, err := s.store.GetNode(id)
	if err != nil {
		return nil, err
	}
	settings, err := s.store.GetAll()
	if err != nil {
		return nil, err
	}
	current := resolveNodeTargets(settings.LatencyTargets, node)
	if !slices.Equal(current, targets) {
		return current, nil
	}
	if err := s.store.InsertLatencySamples(id, res); err != nil {
		return nil, err
	}
	s.WS.setLatency(id, res)
	s.checkLatencyAlert(node, res, settings.Telegram)
	return nil, nil
}

func (s *Server) requestLatency(ctx context.Context, session *peer, targets []p.ProbeTarget) (model.NodeLatency, error) {
	req := p.ProbeLatencyPayload{Targets: targets, Count: 4, TimeoutMs: 1000}
	env, err := s.WS.sendToPeer(ctx, session, p.ProbeLatency, req)
	if err != nil {
		return model.NodeLatency{}, fmt.Errorf("%w: %w", errProbeAgent, err)
	}
	var ack p.ProbeLatencyAckPayload
	if env.Type != p.ProbeLatencyAck || json.Unmarshal(env.Payload, &ack) != nil {
		return model.NodeLatency{}, fmt.Errorf("%w: invalid acknowledgment", errProbeAgent)
	}
	if !ack.OK {
		return model.NodeLatency{}, fmt.Errorf("%w: %s", errProbeAgent, ack.Error)
	}
	if ack.UpdatedAt <= 0 || len(ack.Points) != len(targets) {
		return model.NodeLatency{}, fmt.Errorf("%w: incomplete probe results", errProbeAgent)
	}
	for i, point := range ack.Points {
		if point.Name != targets[i].Name || point.LatencyMs < 0 || point.LossPct < 0 || point.LossPct > 100 {
			return model.NodeLatency{}, fmt.Errorf("%w: invalid point result", errProbeAgent)
		}
	}
	return model.NodeLatency{UpdatedAt: ack.UpdatedAt, Points: ack.Points}, nil
}

func (s *Server) probeInBackground(id int64) {
	if _, err := s.ProbeNode(context.Background(), id); err != nil {
		log.Printf("probe node %d: %v", id, err)
	}
}
