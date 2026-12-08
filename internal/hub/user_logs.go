package hub

import (
	"encoding/csv"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"reflect"
	"strconv"
	"strings"
	"time"

	"github.com/orbishub/orbishub/internal/db"
	"github.com/orbishub/orbishub/internal/model"
	"github.com/orbishub/orbishub/internal/notify"
	p "github.com/orbishub/orbishub/internal/protocol"
)

const maxAccessBatchFromAgent = 500

func (s *Server) recordAccessLogs(nodeID int64, raw json.RawMessage) bool {
	var batch p.AccessLogBatchPayload
	if err := json.Unmarshal(raw, &batch); err != nil {
		log.Printf("decode access log batch (node %d): %v", nodeID, err)
		return true
	}
	if len(batch.Entries) == 0 {
		return true
	}
	entries := batch.Entries
	if len(entries) > maxAccessBatchFromAgent {
		entries = entries[:maxAccessBatchFromAgent]
	}
	inserts := make([]db.AccessLogInsert, 0, len(entries))
	for _, e := range entries {
		inserts = append(inserts, db.AccessLogInsert{
			KernelType:     e.KernelType,
			InboundTag:     e.InboundTag,
			UserID:         e.UserID,
			UserIdentifier: e.UserIdentifier,
			Protocol:       e.Protocol,
			Network:        e.Network,
			SourceIP:       e.SourceIP,
			TargetHost:     e.TargetHost,
			TargetPort:     e.TargetPort,
			Outbound:       e.Outbound,
			HitCount:       e.HitCount,
			OccurredAt:     e.OccurredAt,
		})
	}
	if err := s.store.RecordUserAccessLogs(nodeID, inserts); err != nil {
		log.Printf("record access log batch (node %d): %v", nodeID, err)
	}
	return true
}

func (s *Server) recordUserActivity(r *http.Request, userID int64, username, category, action, detail string) {
	actor := "system"
	clientIP := ""
	if r != nil {
		if a, ok := r.Context().Value(adminKey{}).(model.Admin); ok && a.Username != "" {
			actor = a.Username
		}
		clientIP = s.subscriptionClientIP(r)
	}
	if category == "" {
		category = "admin"
	}
	if len(detail) > 512 {
		detail = detail[:512]
	}
	detail = strings.ToValidUTF8(detail, "")
	entry := model.UserActivityLog{
		UserID:    userID,
		Username:  username,
		Category:  category,
		Action:    action,
		Actor:     actor,
		ClientIP:  clientIP,
		Detail:    detail,
		CreatedAt: time.Now().Unix(),
	}
	if err := s.store.AddUserActivityLog(entry); err != nil {
		log.Printf("record user activity (%s/%s): %v", username, action, err)
	}
}

func formatQuotaSummary(limit int64) string {
	if limit <= 0 {
		return "不限流量"
	}
	return notify.FormatBytes(limit)
}

func formatExpirySummary(expireAt int64) string {
	if expireAt <= 0 {
		return "永不过期"
	}
	return time.Unix(expireAt, 0).UTC().Format("2006-01-02")
}

func formatPolicySummary(pol model.AccessPolicy) string {
	mode := "全部节点"
	if pol.Mode == "filtered" {
		mode = "按条件筛选"
	}
	switch pol.ExternalMode {
	case "all":
		return mode + " + 全部外部节点"
	case "subscriptions":
		return fmt.Sprintf("%s + %d 个外部订阅", mode, len(pol.ExternalSubIDs))
	default:
		return mode
	}
}

func describeUserCreate(u model.User) string {
	parts := []string{
		"配额 " + formatQuotaSummary(u.TrafficLimit),
		"到期 " + formatExpirySummary(u.ExpireAt),
		"策略 " + formatPolicySummary(u.Policy),
	}
	if !u.Enabled {
		parts = append(parts, "初始禁用")
	}
	if strings.TrimSpace(u.Remark) != "" {
		parts = append(parts, "备注 "+strings.TrimSpace(u.Remark))
	}
	return strings.Join(parts, " · ")
}

func classifyUserUpdate(old, next model.User) (action, detail string) {
	var changes []string
	onlyToggle := true
	if old.Username != next.Username {
		onlyToggle = false
		changes = append(changes, fmt.Sprintf("用户名 %s → %s", old.Username, next.Username))
	}
	if old.TrafficLimit != next.TrafficLimit {
		onlyToggle = false
		changes = append(changes, fmt.Sprintf("配额 %s → %s", formatQuotaSummary(old.TrafficLimit), formatQuotaSummary(next.TrafficLimit)))
	}
	if old.ExpireAt != next.ExpireAt {
		onlyToggle = false
		changes = append(changes, fmt.Sprintf("有效期 %s → %s", formatExpirySummary(old.ExpireAt), formatExpirySummary(next.ExpireAt)))
	}
	if old.ResetDay != next.ResetDay {
		onlyToggle = false
		changes = append(changes, fmt.Sprintf("重置日 %d → %d", old.ResetDay, next.ResetDay))
	}
	if !reflect.DeepEqual(old.Policy, next.Policy) {
		onlyToggle = false
		changes = append(changes, "策略 "+formatPolicySummary(next.Policy))
	}
	if old.Remark != next.Remark {
		onlyToggle = false
		changes = append(changes, "更新备注")
	}
	if old.Enabled != next.Enabled {
		if onlyToggle {
			if next.Enabled {
				return "enable", "已启用用户账号"
			}
			return "disable", "已禁用用户账号"
		}
		if next.Enabled {
			changes = append(changes, "状态 → 启用")
		} else {
			changes = append(changes, "状态 → 禁用")
		}
	}
	if len(changes) == 0 {
		return "update", "保存用户配置"
	}
	return "update", strings.Join(changes, "；")
}

func describeUserBatchAction(req batchUsersRequest, old, next model.User) (action, detail string) {
	switch req.Action {
	case "enable":
		return "enable", "批量启用用户账号"
	case "disable":
		return "disable", "批量禁用用户账号"
	case "renew":
		termLabel := req.Term
		switch req.Term {
		case "plus30":
			termLabel = "+30 天"
		case "plus90":
			termLabel = "+90 天"
		case "plusYear":
			termLabel = "+1 年"
		}
		return "renew", fmt.Sprintf("续期 %s → %s", termLabel, formatExpirySummary(next.ExpireAt))
	case "add_traffic":
		return "add_traffic", fmt.Sprintf("增加配额 +%s（当前上限 %s）", notify.FormatBytes(req.DeltaBytes), formatQuotaSummary(next.TrafficLimit))
	case "reset_traffic":
		return "reset_traffic", fmt.Sprintf("重置已用流量（重置前 %s）", notify.FormatBytes(old.TrafficUsed))
	case "policy":
		return "policy", "更新访问策略：" + formatPolicySummary(next.Policy)
	case "delete":
		return "delete", fmt.Sprintf("删除用户账号（累计已用 %s）", notify.FormatBytes(old.TrafficUsed))
	default:
		return req.Action, ""
	}
}

func parseUserLogRange(raw, defaultRange string, allowAll bool) (int64, error) {
	r := strings.TrimSpace(raw)
	if r == "" {
		r = defaultRange
	}
	now := time.Now()
	switch r {
	case "1h":
		return now.Add(-time.Hour).Unix(), nil
	case "24h":
		return now.Add(-24 * time.Hour).Unix(), nil
	case "7d":
		return now.Add(-7 * 24 * time.Hour).Unix(), nil
	case "30d":
		return now.Add(-30 * 24 * time.Hour).Unix(), nil
	case "all":
		if allowAll {
			return 0, nil
		}
	}
	return 0, fmt.Errorf("invalid range")
}

func parseUserActivityFilter(r *http.Request, defaultLimit, maxLimit int) (db.UserActivityLogFilter, error) {
	q := r.URL.Query()
	filter := db.UserActivityLogFilter{
		Category: strings.TrimSpace(q.Get("category")),
		Action:   strings.TrimSpace(q.Get("action")),
		Query:    strings.TrimSpace(q.Get("q")),
		Limit:    defaultLimit,
	}
	if filter.Category != "" && filter.Category != "admin" && filter.Category != "sub" && filter.Category != "system" {
		return filter, fmt.Errorf("invalid category")
	}
	if raw := strings.TrimSpace(q.Get("user_id")); raw != "" {
		v, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || v < 1 {
			return filter, fmt.Errorf("invalid user_id")
		}
		filter.UserID = v
	}
	since, err := parseUserLogRange(q.Get("range"), "7d", true)
	if err != nil {
		return filter, err
	}
	filter.Since = since
	if raw := strings.TrimSpace(q.Get("limit")); raw != "" {
		v, err := strconv.Atoi(raw)
		if err != nil || v < 1 {
			return filter, fmt.Errorf("invalid limit")
		}
		filter.Limit = min(v, maxLimit)
	}
	if raw := strings.TrimSpace(q.Get("offset")); raw != "" {
		v, err := strconv.Atoi(raw)
		if err != nil || v < 0 {
			return filter, fmt.Errorf("invalid offset")
		}
		filter.Offset = v
	}
	return filter, nil
}

func (s *Server) listUserActivityLogs(w http.ResponseWriter, r *http.Request) {
	filter, err := parseUserActivityFilter(r, 50, 200)
	if err != nil {
		fail(w, http.StatusBadRequest, err.Error())
		return
	}
	res, err := s.store.QueryUserActivityLogs(filter, 200)
	result(w, res, err)
}

func (s *Server) exportUserActivityLogs(w http.ResponseWriter, r *http.Request) {
	filter, err := parseUserActivityFilter(r, 500, 2000)
	if err != nil {
		fail(w, http.StatusBadRequest, err.Error())
		return
	}
	format := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("format")))
	if format == "" {
		format = "csv"
	}
	if format != "csv" && format != "json" {
		fail(w, http.StatusBadRequest, "format must be csv or json")
		return
	}
	res, err := s.store.QueryUserActivityLogs(filter, 2000)
	if err != nil {
		result(w, nil, err)
		return
	}
	stamp := time.Now().UTC().Format("20060102-150405")
	w.Header().Set("Cache-Control", "no-store")
	if format == "json" {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="orbishub-user-activity-%s.json"`, stamp))
		_ = json.NewEncoder(w).Encode(res.Items)
		return
	}
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="orbishub-user-activity-%s.csv"`, stamp))
	cw := csv.NewWriter(w)
	_ = cw.Write([]string{"time_utc", "user_id", "username", "category", "action", "actor", "client_ip", "format", "endpoint_count", "detail", "user_agent"})
	for _, item := range res.Items {
		_ = cw.Write([]string{
			time.Unix(item.CreatedAt, 0).UTC().Format(time.RFC3339),
			strconv.FormatInt(item.UserID, 10),
			safeCSVCell(item.Username),
			safeCSVCell(item.Category),
			safeCSVCell(item.Action),
			safeCSVCell(item.Actor),
			safeCSVCell(item.ClientIP),
			safeCSVCell(item.Format),
			strconv.Itoa(item.EndpointCount),
			safeCSVCell(item.Detail),
			safeCSVCell(item.UserAgent),
		})
	}
	cw.Flush()
}

func parseUserAccessFilter(r *http.Request, defaultLimit, maxLimit int) (db.UserAccessLogFilter, error) {
	q := r.URL.Query()
	filter := db.UserAccessLogFilter{
		Network:  strings.ToLower(strings.TrimSpace(q.Get("network"))),
		Outbound: strings.TrimSpace(q.Get("outbound")),
		Query:    strings.TrimSpace(q.Get("q")),
		Limit:    defaultLimit,
	}
	if filter.Network != "" && filter.Network != "tcp" && filter.Network != "udp" {
		return filter, fmt.Errorf("invalid network")
	}
	if raw := strings.TrimSpace(q.Get("user_id")); raw != "" {
		v, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || v < 1 {
			return filter, fmt.Errorf("invalid user_id")
		}
		filter.UserID = v
	}
	if raw := strings.TrimSpace(q.Get("node_id")); raw != "" {
		v, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || v < 1 {
			return filter, fmt.Errorf("invalid node_id")
		}
		filter.NodeID = v
	}
	since, err := parseUserLogRange(q.Get("range"), "24h", false)
	if err != nil {
		return filter, err
	}
	filter.Since = since
	if raw := strings.TrimSpace(q.Get("limit")); raw != "" {
		v, err := strconv.Atoi(raw)
		if err != nil || v < 1 {
			return filter, fmt.Errorf("invalid limit")
		}
		filter.Limit = min(v, maxLimit)
	}
	if raw := strings.TrimSpace(q.Get("before_id")); raw != "" {
		v, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || v < 1 {
			return filter, fmt.Errorf("invalid before_id")
		}
		filter.BeforeID = v
	}
	return filter, nil
}

func (s *Server) listUserAccessLogs(w http.ResponseWriter, r *http.Request) {
	filter, err := parseUserAccessFilter(r, 50, 200)
	if err != nil {
		fail(w, http.StatusBadRequest, err.Error())
		return
	}
	res, err := s.store.QueryUserAccessLogs(filter, 200)
	result(w, res, err)
}

func (s *Server) exportUserAccessLogs(w http.ResponseWriter, r *http.Request) {
	filter, err := parseUserAccessFilter(r, 500, 2000)
	if err != nil {
		fail(w, http.StatusBadRequest, err.Error())
		return
	}
	format := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("format")))
	if format == "" {
		format = "csv"
	}
	if format != "csv" && format != "json" {
		fail(w, http.StatusBadRequest, "format must be csv or json")
		return
	}
	res, err := s.store.QueryUserAccessLogs(filter, 2000)
	if err != nil {
		result(w, nil, err)
		return
	}
	stamp := time.Now().UTC().Format("20060102-150405")
	w.Header().Set("Cache-Control", "no-store")
	if format == "json" {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="orbishub-user-access-%s.json"`, stamp))
		_ = json.NewEncoder(w).Encode(res.Items)
		return
	}
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="orbishub-user-access-%s.csv"`, stamp))
	cw := csv.NewWriter(w)
	_ = cw.Write([]string{"id", "time_utc", "user_id", "username", "node_name", "inbound_name", "kernel_type", "protocol", "network", "source_ip", "target_host", "target_port", "outbound", "hit_count"})
	for _, item := range res.Items {
		_ = cw.Write([]string{
			strconv.FormatInt(item.ID, 10),
			time.Unix(item.OccurredAt, 0).UTC().Format(time.RFC3339),
			strconv.FormatInt(item.UserID, 10),
			safeCSVCell(item.Username),
			safeCSVCell(item.NodeName),
			safeCSVCell(item.InboundName),
			safeCSVCell(item.KernelType),
			safeCSVCell(item.Protocol),
			safeCSVCell(item.Network),
			safeCSVCell(item.SourceIP),
			safeCSVCell(item.TargetHost),
			strconv.Itoa(item.TargetPort),
			safeCSVCell(item.Outbound),
			strconv.Itoa(item.HitCount),
		})
	}
	cw.Flush()
}
