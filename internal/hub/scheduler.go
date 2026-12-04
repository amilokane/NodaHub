package hub

import (
	"context"
	"fmt"
	"log"
	"sync"
	"time"

	"github.com/nodahub/nodahub/internal/db"
	"golang.org/x/sync/errgroup"
)

// StartScheduler runs each maintenance loop independently. Stop waits for in-flight work.
func (s *Server) StartScheduler(parent context.Context) func() {
	ctx, cancel := context.WithCancel(parent)
	var wg sync.WaitGroup
	start := func(interval time.Duration, job func(time.Time) error) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			t := time.NewTicker(interval)
			defer t.Stop()
			for ctx.Err() == nil {
				if e := job(time.Now().UTC()); e != nil {
					log.Printf("maintenance (%s): %v", interval, e)
				}
				select {
				case <-ctx.Done():
					return
				case <-t.C:
				}
			}
		}()
	}
	users := map[string]bool{}
	nodes := map[int64]bool{}
	start(time.Minute, func(now time.Time) error {
		next := map[string]bool{}
		var crossed []string
		r, e := s.store.DB.Query(`SELECT username FROM users WHERE enabled AND ((expire_at>0 AND expire_at<=?) OR (traffic_limit>0 AND traffic_used>=traffic_limit))`, now.Unix())
		if e != nil {
			return e
		}
		for r.Next() {
			var name string
			if e = r.Scan(&name); e != nil {
				r.Close()
				return e
			}
			next[name] = true
			if !users[name] {
				crossed = append(crossed, name)
			}
		}
		e = r.Err()
		r.Close()
		if e != nil {
			return e
		}
		users = next
		if len(crossed) > 0 {
			s.enforce(0, db.Crossing{Users: crossed})
		}
		ns, e := s.store.ListNodes()
		if e != nil {
			return e
		}
		nextNodes := map[int64]bool{}
		for _, n := range ns {
			if n.ExpireAt != nil && !n.ExpireAt.After(now) || n.TrafficLimit > 0 && n.TrafficUsed >= n.TrafficLimit {
				nextNodes[n.ID] = true
				if !nodes[n.ID] {
					s.enforce(n.ID, db.Crossing{Node: true})
				}
			}
		}
		nodes = nextNodes
		return s.checkScheduledAlerts(now, ns)
	})
	start(time.Hour, s.resetMonthly)
	start(5*time.Minute, func(time.Time) error { return s.probeOnline(ctx) })
	start(24*time.Hour, s.pruneHistory)
	start(6*time.Hour, func(now time.Time) error {
		s.certMu.Lock()
		defer s.certMu.Unlock()
		cs, e := s.store.ListCertificates()
		if e != nil {
			return e
		}
		for _, c := range cs {
			if ctx.Err() != nil {
				break
			}
			if c.AutoRenew && c.Provider != "manual" && c.NotAfter < now.AddDate(0, 0, 30).Unix() {
				if e = s.renewCertificate(c); e != nil {
					log.Printf("certificate %d renewal failed", c.ID)
				}
			}
		}
		return nil
	})
	return func() { cancel(); wg.Wait() }
}
func (s *Server) resetMonthly(now time.Time) error {
	tx, e := s.store.DB.Begin()
	if e != nil {
		return e
	}
	defer tx.Rollback()
	month := now.Format("2006-01")
	users, e := tx.Exec(`UPDATE users SET traffic_used=0,upload_used=0,download_used=0,last_reset_at=? WHERE reset_day BETWEEN 1 AND ? AND coalesce(substr(last_reset_at,1,7),'')<?`, now, now.Day(), month)
	if e != nil {
		return e
	}
	nodes, e := tx.Exec(`UPDATE nodes SET config=json_set(config,'$.last_reset_month',?,'$.traffic_used',0,'$.upload_used',0,'$.download_used',0) WHERE json_extract(config,'$.reset_day') BETWEEN 1 AND ? AND coalesce(json_extract(config,'$.last_reset_month'),'')<?`, month, now.Day(), month)
	if e != nil {
		return e
	}
	if e = tx.Commit(); e != nil {
		return e
	}
	n, _ := nodes.RowsAffected()
	u, _ := users.RowsAffected()
	if n+u > 0 {
		ins, e := s.store.ListAllInbounds()
		if e != nil {
			return e
		}
		seen := map[db.NodeKernelRef]bool{}
		for _, i := range ins {
			k := db.NodeKernelRef{NodeID: i.NodeID, KernelType: i.KernelType}
			if i.Enabled && !seen[k] {
				seen[k] = true
				s.backgroundSync(i.NodeID, i.KernelType)
			}
		}
	}
	return nil
}
func (s *Server) pruneHistory(now time.Time) error {
	if _, err := s.store.DB.Exec(`DELETE FROM notification_logs WHERE created_at<?`, now.AddDate(0, 0, -30).Unix()); err != nil {
		return err
	}
	if err := s.store.PruneSubPullLogs(now.AddDate(0, 0, -30).Unix()); err != nil {
		return err
	}
	if err := s.store.PruneLatencyHistory(now.Add(-7 * 24 * time.Hour).Unix()); err != nil {
		return err
	}
	settings, e := s.store.GetAll()
	if e != nil || settings.TrafficRetentionDays <= 0 {
		return e
	}
	_, e = s.store.DB.Exec(`DELETE FROM traffic_hourly WHERE bucket_hour<?`, now.AddDate(0, 0, -settings.TrafficRetentionDays).Truncate(time.Hour).Unix())
	return e
}

func (s *Server) probeOnline(ctx context.Context) error {
	s.WS.mu.Lock()
	ids := make([]int64, 0, len(s.WS.peers))
	for id := range s.WS.peers {
		ids = append(ids, id)
	}
	s.WS.mu.Unlock()

	var group errgroup.Group
	group.SetLimit(16)
	for _, id := range ids {
		if ctx.Err() != nil {
			break
		}
		group.Go(func() error {
			if _, err := s.ProbeNode(ctx, id); err != nil {
				return fmt.Errorf("probe node %d: %w", id, err)
			}
			return nil
		})
	}
	return group.Wait()
}
