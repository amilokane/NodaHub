package notify

import (
	"fmt"
	"html"
	"math"
	"net/url"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/orbishub/orbishub/internal/model"
)

// Message holds both the plain-text summary (stored in notification_logs and
// displayed in the web console) and the rendered Telegram HTML card body.
type Message struct {
	EventType string `json:"event_type"`
	Title     string `json:"title"`
	Summary   string `json:"summary"`
	HTML      string `json:"html"`
}

// PreviewItem represents a rendered sample notification for the Telegram settings preview UI.
type PreviewItem struct {
	EventType string `json:"event_type"`
	Label     string `json:"label"`
	Title     string `json:"title"`
	Summary   string `json:"summary"`
	HTML      string `json:"html"`
}

type cardRow struct {
	Label string
	Value string // already HTML-escaped / formatted
}

func esc(s string) string {
	return html.EscapeString(s)
}

func code(s string) string {
	return "<code>" + esc(s) + "</code>"
}

func bold(s string) string {
	return "<b>" + esc(s) + "</b>"
}

func truncateRunes(s string, maxRunes int) string {
	s = strings.TrimSpace(s)
	if maxRunes <= 0 || utf8.RuneCountInString(s) <= maxRunes {
		return s
	}
	var b strings.Builder
	count := 0
	for _, r := range s {
		if count >= maxRunes-1 {
			break
		}
		b.WriteRune(r)
		count++
	}
	b.WriteRune('…')
	return b.String()
}

// FormatBytes formats a byte count into a concise human-readable string (e.g. "85.4 GB").
func FormatBytes(n int64) string {
	if n < 0 {
		n = 0
	}
	const unit = 1024
	if n < unit {
		return fmt.Sprintf("%d B", n)
	}
	units := []string{"KB", "MB", "GB", "TB", "PB"}
	val := float64(n) / unit
	idx := 0
	for val >= unit && idx < len(units)-1 {
		val /= unit
		idx++
	}
	if val >= 100 {
		return fmt.Sprintf("%.1f %s", val, units[idx])
	}
	return fmt.Sprintf("%.2f %s", val, units[idx])
}

// FormatDurationCN formats a positive duration into concise Chinese text.
func FormatDurationCN(d time.Duration) string {
	if d <= 0 {
		return "不足 1 秒"
	}
	sec := int64(d.Round(time.Second).Seconds())
	if sec < 60 {
		return fmt.Sprintf("%d 秒", max(sec, 1))
	}
	days := sec / 86400
	hours := (sec % 86400) / 3600
	mins := (sec % 3600) / 60
	remSec := sec % 60
	switch {
	case days > 0 && hours > 0:
		return fmt.Sprintf("%d 天 %d 小时", days, hours)
	case days > 0:
		return fmt.Sprintf("%d 天", days)
	case hours > 0 && mins > 0:
		return fmt.Sprintf("%d 小时 %d 分", hours, mins)
	case hours > 0:
		return fmt.Sprintf("%d 小时", hours)
	case remSec > 0:
		return fmt.Sprintf("%d 分 %d 秒", mins, remSec)
	default:
		return fmt.Sprintf("%d 分", mins)
	}
}

// FormatRemainingCN formats the remaining time until target into concise Chinese text.
func FormatRemainingCN(target, now time.Time) string {
	diff := target.Sub(now)
	if diff <= 0 {
		return "已过期"
	}
	if diff < time.Hour {
		mins := max(int(math.Ceil(diff.Minutes())), 1)
		return fmt.Sprintf("剩余约 %d 分钟", mins)
	}
	if diff < 24*time.Hour {
		hours := int(diff.Hours())
		mins := int(diff.Minutes()) % 60
		if mins > 0 {
			return fmt.Sprintf("剩余 %d 小时 %d 分", hours, mins)
		}
		return fmt.Sprintf("剩余 %d 小时", hours)
	}
	days := int(diff.Hours()) / 24
	hours := int(diff.Hours()) % 24
	if hours > 0 {
		return fmt.Sprintf("剩余 %d 天 %d 小时", days, hours)
	}
	return fmt.Sprintf("剩余 %d 天", days)
}

// ProgressBar renders a fixed-width visual progress bar with percentage.
func ProgressBar(pct float64, width int) string {
	if width <= 0 {
		width = 10
	}
	clamped := math.Max(0, math.Min(100, pct))
	filled := int(math.Round(clamped / 100 * float64(width)))
	filled = max(0, min(width, filled))
	return strings.Repeat("▓", filled) + strings.Repeat("░", width-filled) + fmt.Sprintf(" %.1f%%", pct)
}

func formatTime(t time.Time) string {
	if t.IsZero() {
		t = time.Now()
	}
	_, offset := t.Zone()
	if offset == 0 {
		return t.Format("2006-01-02 15:04") + " UTC"
	}
	sign := "+"
	if offset < 0 {
		sign = "-"
		offset = -offset
	}
	h := offset / 3600
	m := (offset % 3600) / 60
	return fmt.Sprintf("%s (%s%02d:%02d)", t.Format("2006-01-02 15:04"), sign, h, m)
}

func safePanelLink(hubURL, relPath, label string) string {
	raw := strings.TrimSpace(hubURL)
	if raw == "" {
		return ""
	}
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" || u.User != nil {
		return ""
	}
	base := strings.TrimRight(u.String(), "/")
	href := base
	if relPath != "" {
		href = base + "/" + strings.TrimLeft(relPath, "/")
	}
	return fmt.Sprintf(`<a href="%s">%s</a>`, esc(href), esc(label))
}

func renderCard(icon, header string, rows []cardRow, note string, hubURL, relPath, linkLabel string, now time.Time) string {
	var b strings.Builder
	if icon != "" {
		b.WriteString(icon)
		b.WriteByte(' ')
	}
	b.WriteString(bold(header))
	if len(rows) > 0 {
		b.WriteString("\n\n<blockquote>")
		for i, row := range rows {
			if i > 0 {
				b.WriteByte('\n')
			}
			b.WriteString(esc(row.Label))
			b.WriteString("：")
			b.WriteString(row.Value)
		}
		b.WriteString("</blockquote>")
	}
	if strings.TrimSpace(note) != "" {
		b.WriteString("\n")
		b.WriteString(esc(truncateRunes(note, 600)))
	}
	b.WriteString("\n\n<i>OrbisHub · ")
	b.WriteString(esc(formatTime(now)))
	b.WriteString("</i>")
	if link := safePanelLink(hubURL, relPath, linkLabel); link != "" {
		b.WriteString(" · ")
		b.WriteString(link)
	}
	return b.String()
}

func BuildTest(appVersion, hubURL string, now time.Time) Message {
	ver := strings.TrimSpace(appVersion)
	if ver == "" {
		ver = "dev"
	}
	if !strings.HasPrefix(ver, "v") {
		ver = "v" + ver
	}
	rows := []cardRow{
		{Label: "连接状态", Value: "Telegram Bot 推送通道正常"},
		{Label: "模板样式", Value: "中文 HTML 结构化卡片"},
		{Label: "实例版本", Value: code(ver)},
	}
	return Message{
		EventType: "test",
		Title:     "OrbisHub 通知测试",
		Summary:   "Telegram 通知通道连接正常，已启用中文 HTML 卡片模板。",
		HTML:      renderCard("✅", "OrbisHub 通知测试", rows, "", hubURL, "/settings?tab=notifications", "通知设置", now),
	}
}

func BuildHostOffline(nodeID int64, name, host string, lastSeen *time.Time, hubURL string, now time.Time) Message {
	displayName := strings.TrimSpace(name)
	if displayName == "" {
		displayName = fmt.Sprintf("主机 #%d", nodeID)
	}
	rows := []cardRow{
		{Label: "主机名称", Value: fmt.Sprintf("%s %s", bold(displayName), code(fmt.Sprintf("#%d", nodeID)))},
	}
	if h := strings.TrimSpace(host); h != "" {
		rows = append(rows, cardRow{Label: "主机地址", Value: code(h)})
	}
	if lastSeen != nil && !lastSeen.IsZero() {
		rows = append(rows, cardRow{Label: "最后心跳", Value: code(formatTime(lastSeen.In(now.Location())))})
	}
	rows = append(rows, cardRow{Label: "当前状态", Value: "Agent 已断开连接"})
	return Message{
		EventType: "host_offline",
		Title:     fmt.Sprintf("主机离线告警 · %s", displayName),
		Summary:   fmt.Sprintf("主机 %s (#%d) 已断开连接。", displayName, nodeID),
		HTML:      renderCard("🔴", "主机离线告警", rows, "", hubURL, fmt.Sprintf("/hosts/%d", nodeID), "查看主机", now),
	}
}

func BuildHostOnline(nodeID int64, name, host string, downtime time.Duration, hubURL string, now time.Time) Message {
	displayName := strings.TrimSpace(name)
	if displayName == "" {
		displayName = fmt.Sprintf("主机 #%d", nodeID)
	}
	rows := []cardRow{
		{Label: "主机名称", Value: fmt.Sprintf("%s %s", bold(displayName), code(fmt.Sprintf("#%d", nodeID)))},
	}
	if h := strings.TrimSpace(host); h != "" {
		rows = append(rows, cardRow{Label: "主机地址", Value: code(h)})
	}
	if downtime > 0 {
		rows = append(rows, cardRow{Label: "离线时长", Value: code(FormatDurationCN(downtime))})
	}
	rows = append(rows, cardRow{Label: "当前状态", Value: "Agent 已恢复在线"})
	summary := fmt.Sprintf("主机 %s (#%d) 已恢复连接。", displayName, nodeID)
	if downtime > 0 {
		summary = fmt.Sprintf("主机 %s (#%d) 已恢复连接（离线 %s）。", displayName, nodeID, FormatDurationCN(downtime))
	}
	return Message{
		EventType: "host_online",
		Title:     fmt.Sprintf("主机恢复在线 · %s", displayName),
		Summary:   summary,
		HTML:      renderCard("🟢", "主机恢复在线", rows, "", hubURL, fmt.Sprintf("/hosts/%d", nodeID), "查看主机", now),
	}
}

func BuildLatencyAlert(nodeID int64, nodeName, probeName string, ok bool, latencyMs int64, lossPct float64, latThresholdMs, lossThresholdPct int, hubURL string, now time.Time) Message {
	displayName := strings.TrimSpace(nodeName)
	if displayName == "" {
		displayName = fmt.Sprintf("主机 #%d", nodeID)
	}
	statusText := "探测异常"
	switch {
	case !ok:
		statusText = "探测超时 / 不可达"
	case lossPct >= float64(lossThresholdPct) && latencyMs >= int64(latThresholdMs):
		statusText = "高延迟且高丢包"
	case lossPct >= float64(lossThresholdPct):
		statusText = "丢包率超限"
	case latencyMs >= int64(latThresholdMs):
		statusText = "网络延迟超限"
	}
	latText := code(fmt.Sprintf("%d ms", latencyMs))
	if !ok {
		latText = code("超时")
	} else if latThresholdMs > 0 {
		latText += fmt.Sprintf("（阈值 %d ms）", latThresholdMs)
	}
	lossText := code(fmt.Sprintf("%.1f%%", lossPct))
	if lossThresholdPct > 0 {
		lossText += fmt.Sprintf("（阈值 %d%%）", lossThresholdPct)
	}
	rows := []cardRow{
		{Label: "主机名称", Value: fmt.Sprintf("%s %s", bold(displayName), code(fmt.Sprintf("#%d", nodeID)))},
		{Label: "探测目标", Value: code(probeName)},
		{Label: "当前延迟", Value: latText},
		{Label: "当前丢包", Value: lossText},
		{Label: "诊断结果", Value: esc(statusText)},
	}
	summary := fmt.Sprintf("主机 %s 探测 %s 异常：%s（延迟 %d ms，丢包 %.1f%%）。", displayName, probeName, statusText, latencyMs, lossPct)
	if !ok {
		summary = fmt.Sprintf("主机 %s 探测 %s 超时不可达（丢包 %.1f%%）。", displayName, probeName, lossPct)
	}
	return Message{
		EventType: "latency_alert",
		Title:     fmt.Sprintf("网络质量异常 · %s", displayName),
		Summary:   summary,
		HTML:      renderCard("🟡", "网络质量异常", rows, "", hubURL, fmt.Sprintf("/hosts/%d", nodeID), "查看主机", now),
	}
}

func BuildQuotaAlert(resourceKind string, resourceID int64, name string, used, limit int64, thresholdPct int, exhausted bool, hubURL string, now time.Time) Message {
	kindLabel, relPath, linkLabel := "用户账号", "/users", "用户管理"
	if resourceKind == "node" {
		kindLabel, relPath, linkLabel = "主机节点", fmt.Sprintf("/hosts/%d", resourceID), "查看主机"
	}
	pct := 0.0
	if limit > 0 {
		pct = float64(used) / float64(limit) * 100
	}
	icon, header, stateText := "🟠", "流量配额预警", fmt.Sprintf("已达告警阈值（%d%%）", thresholdPct)
	if exhausted {
		icon, header, stateText = "🔴", "流量配额耗尽", "已达配额上限，代理访问已暂停"
	}
	remain := max(limit-used, 0)
	rows := []cardRow{
		{Label: "对象类型", Value: esc(kindLabel)},
		{Label: "对象名称", Value: fmt.Sprintf("%s %s", bold(name), code(fmt.Sprintf("#%d", resourceID)))},
		{Label: "已用配额", Value: fmt.Sprintf("%s / %s", code(FormatBytes(used)), code(FormatBytes(limit)))},
		{Label: "使用进度", Value: code(ProgressBar(pct, 10))},
		{Label: "剩余可用", Value: code(FormatBytes(remain))},
		{Label: "当前状态", Value: esc(stateText)},
	}
	summary := fmt.Sprintf("%s %s (#%d) 已使用 %s / %s (%.1f%%)。", kindLabel, name, resourceID, FormatBytes(used), FormatBytes(limit), pct)
	return Message{
		EventType: "quota_alert",
		Title:     fmt.Sprintf("%s · %s", header, name),
		Summary:   summary,
		HTML:      renderCard(icon, header, rows, "", hubURL, relPath, linkLabel, now),
	}
}

func BuildExpiryAlert(resourceKind string, resourceID int64, name, extra string, expireAt time.Time, hubURL string, now time.Time) Message {
	kindLabel, relPath, linkLabel := "用户账号", "/users", "用户管理"
	switch resourceKind {
	case "node":
		kindLabel, relPath, linkLabel = "主机节点", fmt.Sprintf("/hosts/%d", resourceID), "查看主机"
	case "cert":
		kindLabel, relPath, linkLabel = "TLS 证书", "/certificates", "证书管理"
	}
	remain := FormatRemainingCN(expireAt, now)
	expireStr := formatTime(expireAt.In(now.Location()))
	rows := []cardRow{
		{Label: "对象类型", Value: esc(kindLabel)},
		{Label: "对象名称", Value: fmt.Sprintf("%s %s", bold(name), code(fmt.Sprintf("#%d", resourceID)))},
	}
	if strings.TrimSpace(extra) != "" {
		extraLabel := "关联信息"
		if resourceKind == "cert" {
			extraLabel = "证书域名"
		} else if resourceKind == "node" {
			extraLabel = "主机地址"
		}
		rows = append(rows, cardRow{Label: extraLabel, Value: code(extra)})
	}
	rows = append(rows,
		cardRow{Label: "到期时间", Value: code(expireStr)},
		cardRow{Label: "剩余时间", Value: bold(remain)},
	)
	return Message{
		EventType: "expiry_alert",
		Title:     fmt.Sprintf("即将到期提醒 · %s", name),
		Summary:   fmt.Sprintf("%s %s (#%d) 将于 %s 到期（%s）。", kindLabel, name, resourceID, expireStr, remain),
		HTML:      renderCard("⏳", "即将到期提醒", rows, "", hubURL, relPath, linkLabel, now),
	}
}

func BuildDDNSChange(nodeID int64, name string, oldV4, newV4, oldV6, newV6, recordDomain string, hubURL string, now time.Time) Message {
	displayName := strings.TrimSpace(name)
	if displayName == "" {
		displayName = fmt.Sprintf("主机 #%d", nodeID)
	}
	rows := []cardRow{
		{Label: "主机名称", Value: fmt.Sprintf("%s %s", bold(displayName), code(fmt.Sprintf("#%d", nodeID)))},
	}
	var parts []string
	if newV4 != "" && newV4 != oldV4 {
		if oldV4 != "" {
			rows = append(rows, cardRow{Label: "IPv4 变更", Value: fmt.Sprintf("%s → %s", code(oldV4), code(newV4))})
			parts = append(parts, fmt.Sprintf("IPv4 %s → %s", oldV4, newV4))
		} else {
			rows = append(rows, cardRow{Label: "IPv4 地址", Value: code(newV4)})
			parts = append(parts, fmt.Sprintf("IPv4 %s", newV4))
		}
	}
	if newV6 != "" && newV6 != oldV6 {
		if oldV6 != "" {
			rows = append(rows, cardRow{Label: "IPv6 变更", Value: fmt.Sprintf("%s → %s", code(oldV6), code(newV6))})
			parts = append(parts, fmt.Sprintf("IPv6 %s → %s", oldV6, newV6))
		} else {
			rows = append(rows, cardRow{Label: "IPv6 地址", Value: code(newV6)})
			parts = append(parts, fmt.Sprintf("IPv6 %s", newV6))
		}
	}
	summary := fmt.Sprintf("主机 %s (#%d) 公网 IP 已更新：%s。", displayName, nodeID, strings.Join(parts, "，"))
	if strings.TrimSpace(recordDomain) != "" {
		rows = append(rows, cardRow{Label: "同步域名", Value: code(recordDomain)})
		summary += fmt.Sprintf(" DNS 记录 %s 已同步。", recordDomain)
	}
	return Message{
		EventType: "ddns_change",
		Title:     fmt.Sprintf("DDNS IP 变更 · %s", displayName),
		Summary:   summary,
		HTML:      renderCard("🌐", "DDNS 公网 IP 变更", rows, "", hubURL, fmt.Sprintf("/hosts/%d", nodeID), "查看主机", now),
	}
}

func BuildDDNSError(nodeID int64, name, recordDomain, provider, reason string, hubURL string, now time.Time) Message {
	displayName := strings.TrimSpace(name)
	if displayName == "" {
		displayName = fmt.Sprintf("主机 #%d", nodeID)
	}
	cleanReason := truncateRunes(reason, 400)
	rows := []cardRow{
		{Label: "主机名称", Value: fmt.Sprintf("%s %s", bold(displayName), code(fmt.Sprintf("#%d", nodeID)))},
	}
	if strings.TrimSpace(recordDomain) != "" {
		rows = append(rows, cardRow{Label: "目标域名", Value: code(recordDomain)})
	}
	if strings.TrimSpace(provider) != "" {
		rows = append(rows, cardRow{Label: "DNS 服务商", Value: code(provider)})
	}
	rows = append(rows, cardRow{Label: "失败原因", Value: esc(cleanReason)})
	return Message{
		EventType: "ddns_error",
		Title:     fmt.Sprintf("DDNS 同步失败 · %s", displayName),
		Summary:   fmt.Sprintf("主机 %s (#%d) DDNS 同步失败：%s", displayName, nodeID, cleanReason),
		HTML:      renderCard("⚠️", "DDNS 同步失败", rows, "", hubURL, fmt.Sprintf("/hosts/%d", nodeID), "查看主机", now),
	}
}

func BuildCertRenewFailed(certID int64, name, domain, provider, reason string, hubURL string, now time.Time) Message {
	displayName := strings.TrimSpace(name)
	if displayName == "" {
		displayName = domain
	}
	cleanReason := truncateRunes(reason, 400)
	rows := []cardRow{
		{Label: "证书名称", Value: fmt.Sprintf("%s %s", bold(displayName), code(fmt.Sprintf("#%d", certID)))},
	}
	if strings.TrimSpace(domain) != "" {
		rows = append(rows, cardRow{Label: "证书域名", Value: code(domain)})
	}
	if strings.TrimSpace(provider) != "" {
		rows = append(rows, cardRow{Label: "签发方式", Value: code(provider)})
	}
	rows = append(rows, cardRow{Label: "失败原因", Value: esc(cleanReason)})
	return Message{
		EventType: "cert_renew_failed",
		Title:     fmt.Sprintf("证书续签失败 · %s", displayName),
		Summary:   fmt.Sprintf("证书 %s (%s, #%d) 自动续签失败：%s", displayName, domain, certID, cleanReason),
		HTML:      renderCard("🔐", "证书自动续签失败", rows, "", hubURL, "/certificates", "证书管理", now),
	}
}

// BuildGeneric wraps a plain title and message into the unified HTML card style.
func BuildGeneric(eventType, title, message, hubURL string, now time.Time) Message {
	icon := "🔔"
	switch eventType {
	case "host_offline":
		icon = "🔴"
	case "host_online":
		icon = "🟢"
	case "latency_alert":
		icon = "🟡"
	case "quota_alert":
		icon = "🟠"
	case "expiry_alert":
		icon = "⏳"
	case "ddns_change":
		icon = "🌐"
	case "ddns_error":
		icon = "⚠️"
	case "cert_renew_failed":
		icon = "🔐"
	case "test":
		icon = "✅"
	}
	rows := []cardRow{}
	if strings.TrimSpace(message) != "" {
		rows = append(rows, cardRow{Label: "事件详情", Value: esc(truncateRunes(message, 800))})
	}
	return Message{
		EventType: eventType,
		Title:     title,
		Summary:   message,
		HTML:      renderCard(icon, title, rows, "", hubURL, "", "打开控制台", now),
	}
}

// BuildPreviews returns sample rendered cards for every Telegram event type.
func BuildPreviews(cfg model.TelegramConfig, appVersion, hubURL string, now time.Time) []PreviewItem {
	lastSeen := now.Add(-35 * time.Second)
	quotaLimit := int64(200) << 30
	pct := max(cfg.QuotaThresholdPct, 1)
	quotaUsed := quotaLimit / 100 * int64(pct)
	latThreshold := max(cfg.LatencyThresholdMs, 10)
	lossThreshold := max(cfg.LossThresholdPct, 1)

	samples := []struct {
		label string
		msg   Message
	}{
		{"测试通知", BuildTest(appVersion, hubURL, now)},
		{"主机离线", BuildHostOffline(3, "HK-Edge-01", "hk1.example.com", &lastSeen, hubURL, now)},
		{"主机恢复", BuildHostOnline(3, "HK-Edge-01", "hk1.example.com", 4*time.Minute+18*time.Second, hubURL, now)},
		{"延迟丢包", BuildLatencyAlert(5, "JP-Tokyo-02", "电信上海", true, int64(latThreshold+48), float64(lossThreshold)+5.0, latThreshold, lossThreshold, hubURL, now)},
		{"配额预警", BuildQuotaAlert("user", 12, "alice", quotaUsed, quotaLimit, pct, pct >= 100, hubURL, now)},
		{"到期提醒", BuildExpiryAlert("cert", 4, "Edge Wildcard", "*.example.com", now.Add(5*24*time.Hour+6*time.Hour), hubURL, now)},
		{"DDNS 变更", BuildDDNSChange(7, "Home-ISP", "198.51.100.12", "203.0.113.45", "", "", "home.example.com", hubURL, now)},
		{"DDNS 异常", BuildDDNSError(7, "Home-ISP", "home.example.com", "cloudflare", "Cloudflare API HTTP 503: upstream timeout", hubURL, now)},
		{"证书续签失败", BuildCertRenewFailed(4, "Edge Wildcard", "*.example.com", "acme / dns-01", "DNS propagation timeout waiting for TXT record", hubURL, now)},
	}
	out := make([]PreviewItem, 0, len(samples))
	for _, s := range samples {
		out = append(out, PreviewItem{
			EventType: s.msg.EventType,
			Label:     s.label,
			Title:     s.msg.Title,
			Summary:   s.msg.Summary,
			HTML:      s.msg.HTML,
		})
	}
	return out
}
