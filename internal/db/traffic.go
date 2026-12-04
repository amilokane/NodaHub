package db

import (
	"database/sql"
	"errors"
	p "github.com/nodahub/nodahub/internal/protocol"
	"math"
	"strconv"
	"strings"
	"time"
)

type Crossing struct {
	Node  bool
	Users []string
}

func (s *Store) BookTraffic(node int64, entries []p.TrafficReportPayload, now time.Time) (cross Crossing, err error) {
	tx, e := s.DB.Begin()
	if e != nil {
		return cross, e
	}
	defer tx.Rollback()
	n, e := scanNode(tx.QueryRow(`SELECT `+columns+` FROM nodes WHERE id=?`, node))
	if e != nil {
		return cross, e
	}
	m := n.TrafficMultiplier
	if m <= 0 {
		m = 1
	}
	bucket := now.UTC().Truncate(time.Hour).Unix()
	var up, down int64
	for _, v := range entries {
		if v.Upload < 0 || v.Download < 0 {
			return cross, errors.New("negative traffic")
		}
		u, d := int64(float64(v.Upload)*m), int64(float64(v.Download)*m)
		if u < 0 || d < 0 || u > math.MaxInt64-d || up > math.MaxInt64-u || down > math.MaxInt64-d {
			return cross, errors.New("traffic overflow")
		}
		up += u
		down += d
		var uid, in, used, limit int64
		name := v.UserIdentifier
		if name == "" {
			name = v.UserID
		}
		if name != "" {
			e = tx.QueryRow(`SELECT id,traffic_used,traffic_limit FROM users WHERE username=?`, name).Scan(&uid, &used, &limit)
			if e != nil && !errors.Is(e, sql.ErrNoRows) {
				return cross, e
			}
		}
		if uid != 0 {
			if used > math.MaxInt64-(u+d) {
				return cross, errors.New("user traffic overflow")
			}
			if used < limit && used+u+d >= limit {
				cross.Users = append(cross.Users, name)
			}
			if _, e = tx.Exec(`UPDATE users SET upload_used=upload_used+?,download_used=download_used+?,traffic_used=traffic_used+? WHERE id=?`, u, d, u+d, uid); e != nil {
				return cross, e
			}
			if tag, ok := strings.CutPrefix(v.InboundTag, "in-"); ok {
				id, _ := strconv.ParseInt(tag, 10, 64)
				e = tx.QueryRow(`SELECT id FROM inbounds WHERE node_id=? AND id=?`, node, id).Scan(&in)
				if e != nil && !errors.Is(e, sql.ErrNoRows) {
					return cross, e
				}
			}
		}
		if _, e = tx.Exec(`INSERT INTO traffic_hourly VALUES(?,?,?,?,?,?) ON CONFLICT(bucket_hour,node_id,user_id,inbound_id) DO UPDATE SET upload=upload+excluded.upload, download=download+excluded.download`, bucket, node, uid, in, u, d); e != nil {
			return cross, e
		}
	}
	if up > math.MaxInt64-down || n.TrafficUsed > math.MaxInt64-(up+down) {
		return cross, errors.New("node traffic overflow")
	}
	used := n.TrafficUsed + up + down
	cross.Node = n.TrafficUsed < n.TrafficLimit && used >= n.TrafficLimit
	_, e = tx.Exec(`UPDATE nodes SET config=json_set(config,'$.upload_used',?,'$.download_used',?,'$.traffic_used',?) WHERE id=?`, n.UploadUsed+up, n.DownloadUsed+down, used, node)
	if e != nil {
		return cross, e
	}
	return cross, tx.Commit()
}
