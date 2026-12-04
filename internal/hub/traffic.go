package hub

import (
	"context"
	"encoding/json"
	"net/http"
	"sort"
	"strconv"
	"time"

	"github.com/nodahub/nodahub/internal/db"
	p "github.com/nodahub/nodahub/internal/protocol"
)

func (s *Server) traffic(id int64, raw json.RawMessage) bool {
	var v struct {
		p.TrafficReportPayload
		Entries []p.TrafficReportPayload `json:"entries"`
	}
	if json.Unmarshal(raw, &v) != nil {
		return false
	}
	if v.Entries == nil {
		v.Entries = []p.TrafficReportPayload{v.TrafficReportPayload}
	}
	cross, e := s.store.BookTraffic(id, v.Entries, time.Now())
	if e != nil {
		return false
	}
	if cross.Node || len(cross.Users) > 0 {
		go s.enforce(id, cross)
	}
	return true
}
func (s *Server) enforce(id int64, c db.Crossing) {
	ins, e := s.store.ListAllInbounds()
	if e != nil {
		return
	}
	seen := map[db.NodeKernelRef]bool{}
	for _, i := range ins {
		ref := db.NodeKernelRef{NodeID: i.NodeID, KernelType: i.KernelType}
		if !i.Enabled || seen[ref] || i.NodeID != id && len(c.Users) == 0 {
			continue
		}
		seen[ref] = true
		if i.KernelType == "singbox" {
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			s.WS.SendCommand(ctx, i.NodeID, p.KickUser, p.KickUserPayload{Identifiers: c.Users, All: i.NodeID == id && c.Node})
			cancel()
		}
		s.backgroundSync(i.NodeID, i.KernelType)
	}
}
func (s *Server) summary(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	span := q.Get("range")
	if span == "" {
		span = "24h"
	}
	hours := map[string]int{"24h": 24, "7d": 168, "30d": 720}[span]
	if hours == 0 && span != "all" {
		fail(w, 400, "invalid range")
		return
	}
	where := ` WHERE 1=1`
	var args []any
	if span != "all" {
		now := time.Now().UTC().Truncate(time.Hour)
		where = ` WHERE t.bucket_hour BETWEEN ? AND ?`
		args = append(args, now.Add(-time.Duration(hours-1)*time.Hour).Unix(), now.Unix())
	}
	for _, k := range []string{"node_id", "user_id"} {
		if raw := q.Get(k); raw != "" {
			id, e := strconv.ParseInt(raw, 10, 64)
			if e != nil || id < 0 {
				fail(w, 400, "invalid filter")
				return
			}
			where += " AND t." + k + "=?"
			args = append(args, id)
		}
	}
	summary, e := s.trafficSummary(r.Context(), span, where, args)
	result(w, summary, e)
}

func (s *Server) trafficSummary(ctx context.Context, span, where string, args []any) (map[string]any, error) {
	tx, e := s.store.DB.BeginTx(ctx, nil)
	if e != nil {
		return nil, e
	}
	defer tx.Rollback()

	bucket := "t.bucket_hour"
	if span == "all" {
		var daily bool
		e = tx.QueryRowContext(ctx, `SELECT COALESCE(MAX(t.bucket_hour)-MIN(t.bucket_hour), 0) > 72*3600
			FROM traffic_hourly t`+where, args...).Scan(&daily)
		if e != nil {
			return nil, e
		}
		if daily {
			bucket = "t.bucket_hour - (t.bucket_hour % 86400)"
		}
	}
	rows, e := tx.QueryContext(ctx, `SELECT `+bucket+` AS bucket, t.node_id, COALESCE(json_extract(n.config,'$.name'),''),
		t.user_id, COALESCE(u.username,''), SUM(t.upload), SUM(t.download)
		FROM traffic_hourly t JOIN nodes n ON n.id=t.node_id LEFT JOIN users u ON u.id=t.user_id`+where+`
		GROUP BY bucket,t.node_id,t.user_id ORDER BY bucket,t.node_id,t.user_id`, args...)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	type record = map[string]any
	series, nodes, users := []record{}, []record{}, []record{}
	bs, ns, us := map[int64]int{}, map[int64]int{}, map[int64]int{}
	var totalUp, totalDown int64
	add := func(out *[]record, index map[int64]int, id int64, row record, u, d int64) {
		pos, ok := index[id]
		if !ok {
			pos = len(*out)
			index[id] = pos
			row["upload"], row["download"] = int64(0), int64(0)
			*out = append(*out, row)
		}
		v := (*out)[pos]
		v["upload"] = v["upload"].(int64) + u
		v["download"] = v["download"].(int64) + d
	}
	for rows.Next() {
		var b, n, user, u, d int64
		var name, username string
		if e = rows.Scan(&b, &n, &name, &user, &username, &u, &d); e != nil {
			return nil, e
		}
		totalUp += u
		totalDown += d
		add(&series, bs, b, record{"hour": b}, u, d)
		add(&nodes, ns, n, record{"node_id": n, "node_name": name}, u, d)
		if user != 0 {
			add(&users, us, user, record{"user_id": user, "username": username}, u, d)
		}
	}
	if e = rows.Err(); e != nil {
		return nil, e
	}
	protocols := []record{}
	pr, e := tx.QueryContext(ctx, `SELECT i.protocol,i.kernel_type,SUM(t.upload),SUM(t.download)
		FROM traffic_hourly t JOIN inbounds i ON i.id=t.inbound_id`+where+` AND t.inbound_id>0
		GROUP BY i.protocol,i.kernel_type ORDER BY SUM(t.upload)+SUM(t.download) DESC,i.protocol,i.kernel_type`, args...)
	if e != nil {
		return nil, e
	}
	defer pr.Close()
	for pr.Next() {
		var proto, kind string
		var up, down int64
		if e = pr.Scan(&proto, &kind, &up, &down); e != nil {
			return nil, e
		}
		protocols = append(protocols, record{"protocol": proto, "kernel_type": kind, "upload": up, "download": down})
	}
	if e = pr.Err(); e != nil {
		return nil, e
	}
	total := func(r record) int64 { return r["upload"].(int64) + r["download"].(int64) }
	for _, rs := range [][]record{nodes, users} {
		sort.SliceStable(rs, func(i, j int) bool { return total(rs[i]) > total(rs[j]) })
	}
	return record{"range": span, "series": series, "by_protocol": protocols, "by_node": nodes, "by_user": users, "total_upload": totalUp, "total_download": totalDown}, tx.Commit()
}
