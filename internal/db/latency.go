package db

import (
	"encoding/json"
	"time"

	"github.com/nodahub/nodahub/internal/model"
)

const latencySchema = `
CREATE TABLE IF NOT EXISTS node_latency_history (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    node_id INTEGER NOT NULL REFERENCES nodes(id) ON DELETE CASCADE,
    target_name TEXT NOT NULL,
    ok INTEGER NOT NULL DEFAULT 0,
    latency_ms INTEGER NOT NULL DEFAULT 0,
    loss_pct REAL NOT NULL DEFAULT 0,
    sampled_at INTEGER NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_latency_node_time ON node_latency_history(node_id, sampled_at);
CREATE TABLE IF NOT EXISTS node_latency_latest (
    node_id INTEGER PRIMARY KEY REFERENCES nodes(id) ON DELETE CASCADE,
    snapshot TEXT NOT NULL
);
INSERT OR IGNORE INTO settings VALUES('latency_targets', '[]');
`

type LatencySample struct {
	TargetName string
	SampledAt  int64
	OK         bool
	LatencyMs  int64
	LossPct    float64
}

// SetNodeLatencyTargets updates just the selection, preserving concurrent
// traffic accounting. Disabling the last target also clears the saved snapshot.
func (s *Store) SetNodeLatencyTargets(nodeID int64, selection *model.NodeLatencyTargets, clearLatest bool) error {
	value, err := json.Marshal(selection)
	if err != nil {
		return err
	}
	tx, err := s.DB.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err = affected(tx.Exec(`UPDATE nodes SET config=json_set(config, '$.latency_targets', json(?)), updated_at=? WHERE id=?`,
		string(value), time.Now().UTC(), nodeID)); err != nil {
		return err
	}
	if clearLatest {
		if _, err = tx.Exec(`DELETE FROM node_latency_latest WHERE node_id=?`, nodeID); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (s *Store) InsertLatencySamples(nodeID int64, res model.NodeLatency) error {
	if len(res.Points) == 0 {
		_, err := s.DB.Exec(`DELETE FROM node_latency_latest WHERE node_id=?`, nodeID)
		return err
	}
	snapshot, err := json.Marshal(res)
	if err != nil {
		return err
	}
	tx, err := s.DB.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	stmt, err := tx.Prepare(`INSERT INTO node_latency_history
		(node_id,target_name,ok,latency_ms,loss_pct,sampled_at) VALUES(?,?,?,?,?,?)`)
	if err != nil {
		return err
	}
	defer stmt.Close()
	for _, p := range res.Points {
		if _, err := stmt.Exec(nodeID, p.Name, p.OK, p.LatencyMs, p.LossPct, res.UpdatedAt); err != nil {
			return err
		}
	}
	// Two probes can finish in one second. Keeping the complete last response
	// preserves that batch boundary, target order and per-target errors on restart.
	_, err = tx.Exec(`INSERT INTO node_latency_latest(node_id,snapshot) VALUES(?,?)
		ON CONFLICT(node_id) DO UPDATE SET snapshot=excluded.snapshot`, nodeID, string(snapshot))
	if err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) QueryLatencyHistory(nodeID int64, sinceUnix int64) ([]LatencySample, error) {
	rows, err := s.DB.Query(`SELECT target_name,sampled_at,ok,latency_ms,loss_pct FROM node_latency_history
		WHERE node_id=? AND sampled_at>=? ORDER BY sampled_at,id`, nodeID, sinceUnix)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	samples := []LatencySample{}
	for rows.Next() {
		var p LatencySample
		if err := rows.Scan(&p.TargetName, &p.SampledAt, &p.OK, &p.LatencyMs, &p.LossPct); err != nil {
			return nil, err
		}
		samples = append(samples, p)
	}
	return samples, rows.Err()
}

func (s *Store) LatestLatencyByNode() (map[int64]model.NodeLatency, error) {
	rows, err := s.DB.Query(`SELECT node_id,snapshot FROM node_latency_latest`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	latest := make(map[int64]model.NodeLatency)
	for rows.Next() {
		var id int64
		var data []byte
		var res model.NodeLatency
		if err := rows.Scan(&id, &data); err != nil {
			return nil, err
		}
		if err := json.Unmarshal(data, &res); err != nil {
			return nil, err
		}
		latest[id] = res
	}
	return latest, rows.Err()
}

func (s *Store) PruneLatencyHistory(beforeUnix int64) error {
	_, err := s.DB.Exec(`DELETE FROM node_latency_history WHERE sampled_at<?`, beforeUnix)
	return err
}
