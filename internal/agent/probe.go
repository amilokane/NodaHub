package agent

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"net"
	"net/netip"
	"os"
	"strconv"
	"sync"
	"syscall"
	"time"

	"github.com/orbishub/orbishub/internal/model"
	p "github.com/orbishub/orbishub/internal/protocol"
)

func handleProbe(ctx context.Context, raw json.RawMessage, allowLocal bool) p.ProbeLatencyAckPayload {
	var req p.ProbeLatencyPayload
	if err := json.Unmarshal(raw, &req); err != nil {
		return p.ProbeLatencyAckPayload{CommandAckPayload: p.CommandAckPayload{Error: "invalid probe payload"}}
	}
	return probeLatency(ctx, req, allowLocal)
}

func probeLatency(ctx context.Context, req p.ProbeLatencyPayload, allowLocal bool) p.ProbeLatencyAckPayload {
	ack := p.ProbeLatencyAckPayload{}
	if len(req.Targets) > 30 || req.Count < 0 || req.Count > 20 || req.TimeoutMs < 0 || req.TimeoutMs > 25000 {
		ack.Error = "invalid probe parameters"
		return ack
	}
	if req.Count == 0 {
		req.Count = 4
	}
	if req.TimeoutMs == 0 {
		req.TimeoutMs = 1000
	}
	ctx, cancel := context.WithTimeout(ctx, 25*time.Second)
	defer cancel()
	timeout := time.Duration(req.TimeoutMs) * time.Millisecond
	points := make([]model.LatencyPointResult, len(req.Targets))
	jobs := make(chan int, len(points))
	for i := range points {
		jobs <- i
	}
	close(jobs)
	var wg sync.WaitGroup
	for range min(len(points), 8) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range jobs {
				if ctx.Err() != nil {
					return
				}
				points[i] = probePoint(ctx, req.Targets[i], req.Count, timeout, allowLocal)
			}
		}()
	}
	wg.Wait()
	if err := ctx.Err(); err != nil {
		ack.Error = err.Error()
		return ack
	}
	ack.OK = true
	ack.UpdatedAt = time.Now().Unix()
	ack.Points = points
	return ack
}

// DNS is resolved on the agent. Check the actual address selected for each
// target before connect, including IP literals and fallback DNS answers.
func checkProbeAddress(_, address string, _ syscall.RawConn) error {
	peer, err := netip.ParseAddrPort(address)
	if err != nil {
		return err
	}
	if model.IsBlockedPublicAddr(peer.Addr()) {
		return errors.New("target resolves to a local or private address")
	}
	return nil
}

func probePoint(ctx context.Context, target p.ProbeTarget, count int, timeout time.Duration, allowLocal bool) model.LatencyPointResult {
	result := model.LatencyPointResult{Name: target.Name}
	addr := net.JoinHostPort(target.Host, strconv.Itoa(target.Port))
	dialer := net.Dialer{Timeout: timeout}
	if !allowLocal {
		dialer.Control = checkProbeAddress
	}
	var elapsed time.Duration
	var success int
	lastError := "connection failed"
	for i := range count {
		if i > 0 {
			select {
			case <-ctx.Done():
				return result
			case <-time.After(120 * time.Millisecond):
			}
		}
		start := time.Now()
		conn, err := dialer.DialContext(ctx, "tcp", addr)
		duration := time.Since(start)
		if err != nil {
			if os.IsTimeout(err) {
				lastError = "timeout"
			} else {
				lastError = "connection failed"
			}
			continue
		}
		conn.Close()
		success++
		elapsed += duration
	}
	result.LossPct = float64(count-success) / float64(count) * 100
	if success > 0 {
		result.OK = true
		result.LatencyMs = int64(math.Round(float64(elapsed) / float64(success) / float64(time.Millisecond)))
	} else {
		result.Error = lastError
	}
	return result
}
