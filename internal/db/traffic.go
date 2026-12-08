package db

import (
	"database/sql"
	"errors"
	"github.com/google/uuid"
	"github.com/orbishub/orbishub/internal/model"
	p "github.com/orbishub/orbishub/internal/protocol"
	"math"
	"strconv"
	"strings"
	"time"
)

type Crossing struct {
	Node          bool
	Users         []string
	UserIDs       []int64
	QuotaRestored bool
}

func (s *Store) BookTraffic(node int64, entries []p.TrafficReportPayload, now time.Time) (cross Crossing, err error) {
	return s.bookTraffic(node, "", 0, entries, now)
}
func (s *Store) BookBatch(node int64, batch p.TrafficBatchPayload, now time.Time) (Crossing, error) {
	if _, err := uuid.Parse(batch.Stream); err != nil || batch.Sequence <= 0 || len(batch.Entries) == 0 {
		return Crossing{}, errors.New("invalid traffic batch")
	}
	return s.bookTraffic(node, batch.Stream, batch.Sequence, batch.Entries, now)
}
func (s *Store) bookTraffic(node int64, stream string, sequence int64, entries []p.TrafficReportPayload, now time.Time) (cross Crossing, err error) {
	tx, e := s.DB.Begin()
	if e != nil {
		return cross, e
	}
	defer tx.Rollback()
	if stream != "" {
		res, err := tx.Exec(`INSERT INTO traffic_streams(node_id,stream,sequence) VALUES(?,?,?) ON CONFLICT(node_id,stream) DO UPDATE SET sequence=excluded.sequence WHERE sequence < excluded.sequence`, node, stream, sequence)
		if err != nil {
			return cross, err
		}
		changed, err := res.RowsAffected()
		if err != nil || changed == 0 {
			return cross, err
		}
	}
	n, e := scanNode(tx.QueryRow(`SELECT `+columns+` FROM nodes WHERE id=?`, node))
	if e != nil {
		return cross, e
	}
	m := n.TrafficMultiplier
	if m <= 0 {
		m = 1
	}
	nodeReset := nodeTrafficReset(n)
	if boundary := monthlyBoundary(now, n.ResetDay); boundary.After(nodeReset) && n.CreatedAt.Before(boundary) {
		used, err := resetMonthlyAccount(tx, true, n.ID, boundary)
		if err != nil {
			return cross, err
		}
		cross.QuotaRestored = n.TrafficLimit > 0 && n.TrafficUsed >= n.TrafficLimit && used.up+used.down < n.TrafficLimit
		n.UploadUsed, n.DownloadUsed, n.TrafficUsed = used.up, used.down, used.up+used.down
		nodeReset = boundary
	}
	var up, down int64
	for _, v := range entries {
		collected := now
		if v.CollectedAt != 0 {
			collected = time.Unix(0, v.CollectedAt)
		}
		bucket := collected.UTC().Truncate(time.Hour).Unix()
		if v.Upload < 0 || v.Download < 0 {
			return cross, errors.New("negative traffic")
		}
		u, d := int64(float64(v.Upload)*m), int64(float64(v.Download)*m)
		if u < 0 || d < 0 || u > math.MaxInt64-d {
			return cross, errors.New("traffic overflow")
		}
		if !collected.Before(nodeReset) {
			if up > math.MaxInt64-u || down > math.MaxInt64-d {
				return cross, errors.New("node traffic overflow")
			}
			up += u
			down += d
		}
		var uid, in, used, limit int64
		var username string
		var userReset *time.Time
		var created time.Time
		var day int
		const userQuery = `SELECT id,username,traffic_used,traffic_limit,last_reset_at,created_at,reset_day FROM users WHERE `
		var row *sql.Row
		if v.UserID == 0 {
			if raw, ok := strings.CutPrefix(v.UserIdentifier, model.DefaultAccountStatsPrefix); ok {
				if id, err := strconv.ParseInt(raw, 10, 64); err == nil && id > 0 {
					v.UserID = id
				}
			}
		}
		if v.UserID != 0 {
			row = tx.QueryRow(userQuery+"id=?", v.UserID)
		} else if v.UserIdentifier != "" && v.UserIdentifier != "default" && !strings.HasPrefix(v.UserIdentifier, "@orbishub-relay:") {
			// A name-only "default" from an old config is ambiguous. Stable
			// IDs above still book personal accounts with that username.
			row = tx.QueryRow(userQuery+"username=?", v.UserIdentifier)
		}
		if row != nil {
			e = row.Scan(&uid, &username, &used, &limit, &userReset, &created, &day)
			if e != nil && !errors.Is(e, sql.ErrNoRows) {
				return cross, e
			}
		}
		if boundary := monthlyBoundary(now, day); uid != 0 && created.Before(boundary) && (userReset == nil || boundary.After(*userReset)) {
			usage, err := resetMonthlyAccount(tx, false, uid, boundary)
			if err != nil {
				return cross, err
			}
			cross.QuotaRestored = cross.QuotaRestored || limit > 0 && used >= limit && usage.up+usage.down < limit
			used = usage.up + usage.down
			userReset = &boundary
		}
		if uid != 0 && (userReset == nil || !collected.Before(*userReset)) {
			if used > math.MaxInt64-(u+d) {
				return cross, errors.New("user traffic overflow")
			}
			if used < limit && used+u+d >= limit {
				cross.Users = append(cross.Users, username)
				cross.UserIDs = append(cross.UserIDs, uid)
			}
			if _, e = tx.Exec(`UPDATE users SET upload_used=upload_used+?,download_used=download_used+?,traffic_used=traffic_used+? WHERE id=?`, u, d, u+d, uid); e != nil {
				return cross, e
			}
		}
		if tag, ok := strings.CutPrefix(v.InboundTag, "in-"); ok {
			id, _ := strconv.ParseInt(tag, 10, 64)
			e = tx.QueryRow(`SELECT id FROM inbounds WHERE node_id=? AND id=?`, node, id).Scan(&in)
			if e != nil && !errors.Is(e, sql.ErrNoRows) {
				return cross, e
			}
		}
		// History can outlive a user row. A delayed report for a deleted
		// account retains its identity just like bytes booked before deletion.
		historyUser := uid
		if v.UserID > 0 {
			historyUser = v.UserID
		}
		if _, e = tx.Exec(`INSERT INTO traffic_hourly VALUES(?,?,?,?,?,?) ON CONFLICT(bucket_hour,node_id,user_id,inbound_id) DO UPDATE SET upload=upload+excluded.upload, download=download+excluded.download`, bucket, node, historyUser, in, u, d); e != nil {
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
