package hub

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/orbishub/orbishub/internal/model"
	"github.com/orbishub/orbishub/internal/notify"
)

func (s *Server) testNotification(w http.ResponseWriter, r *http.Request) {
	settings, err := s.store.GetAll()
	if err != nil {
		result(w, nil, err)
		return
	}
	cfg := settings.Telegram
	var draft *struct {
		BotToken *string `json:"bot_token"`
		ChatID   *string `json:"chat_id"`
		APIBase  *string `json:"api_base"`
	}
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20))
	if err := decoder.Decode(&draft); err != io.EOF {
		if err != nil || draft == nil || decoder.Decode(new(any)) != io.EOF {
			fail(w, 400, "invalid JSON")
			return
		}
		if draft.BotToken != nil && strings.TrimSpace(*draft.BotToken) != "" {
			cfg.BotToken = *draft.BotToken
		}
		if draft.ChatID != nil {
			cfg.ChatID = *draft.ChatID
		}
		if draft.APIBase != nil {
			cfg.APIBase = *draft.APIBase
		}
	}
	cfg.Enabled = true
	if err := cfg.Validate(); err != nil {
		fail(w, 400, err.Error())
		return
	}
	if s.notificationClient == nil {
		if err := notify.ValidatePublicAPIBase(cfg.APIBase); err != nil {
			fail(w, 400, err.Error())
			return
		}
	}
	sendErr, dbErr := s.sendNotification(r.Context(), cfg, model.NotificationLog{
		EventType: "test", TargetKey: "test", Title: "OrbisHub test notification", Message: "Telegram notifications are connected.",
	})
	if dbErr != nil {
		result(w, nil, dbErr)
	} else if sendErr != nil {
		fail(w, 502, sendErr.Error())
	} else {
		reply(w, 200, ok)
	}
}

func (s *Server) notificationLogs(w http.ResponseWriter, r *http.Request) {
	limit := 50
	if raw := r.URL.Query().Get("limit"); raw != "" {
		value, err := strconv.Atoi(raw)
		if err != nil || value < 1 {
			fail(w, 400, "invalid limit")
			return
		}
		limit = min(value, 200)
	}
	rows, err := s.store.NotificationLogs(limit)
	result(w, rows, err)
}

func (s *Server) sendNotification(ctx context.Context, cfg model.TelegramConfig, n model.NotificationLog) (sendErr, dbErr error) {
	if cfg.BotToken != "" {
		n.Title = strings.ReplaceAll(n.Title, cfg.BotToken, "[redacted]")
		n.Message = strings.ReplaceAll(n.Message, cfg.BotToken, "[redacted]")
	}
	sendErr = notify.SendTelegram(ctx, s.notificationClient, cfg, n.Title+"\n"+n.Message)
	n.CreatedAt = time.Now().Unix()
	n.Status = "sent"
	if sendErr != nil {
		n.Status, n.Error = "failed", sendErr.Error()
	}
	return sendErr, s.store.AddNotificationLog(n)
}

func eventEnabled(c model.TelegramConfig, event string) bool {
	if !c.Enabled {
		return false
	}
	switch event {
	case "host_offline", "host_online":
		return c.Events.HostOffline
	case "quota_alert":
		return c.Events.QuotaAlert
	case "latency_alert":
		return c.Events.LatencyAlert
	case "expiry_alert":
		return c.Events.ExpiryAlert
	case "ddns_change", "ddns_error":
		return c.Events.DDNSAlert
	case "cert_renew_failed":
		return c.Events.CertAlert
	}
	return false
}

// A result is buffered so callers can ignore it unless a dependent event
// (host recovery) needs confirmation that Telegram accepted the first alert.
func (s *Server) notifyEvent(eventType, targetKey, title, message string, cooldown time.Duration) <-chan bool {
	done := make(chan bool, 1)
	key := [2]string{eventType, targetKey}
	if _, busy := s.notificationsInFlight.LoadOrStore(key, struct{}{}); busy {
		close(done)
		return done
	}
	s.goBackground(func() {
		var sent bool
		defer func() {
			s.notificationsInFlight.Delete(key)
			done <- sent
			close(done)
		}()
		cfg, err := s.store.GetAll()
		if err != nil || !eventEnabled(cfg.Telegram, eventType) {
			return
		}
		if cooldown < 0 {
			cooldown = time.Duration(cfg.Telegram.CooldownMinutes) * time.Minute
		}
		if cooldown > 0 {
			recent, err := s.store.RecentlyNotified(eventType, targetKey, time.Now().Add(-cooldown).Unix())
			if err != nil || recent {
				return
			}
		}
		sendErr, dbErr := s.sendNotification(context.Background(), cfg.Telegram, model.NotificationLog{
			EventType: eventType, TargetKey: targetKey, Title: title, Message: message,
		})
		if dbErr != nil {
			log.Printf("record notification: %v", dbErr)
		}
		sent = sendErr == nil
	})
	return done
}

type offlineAlert struct {
	timer *time.Timer
	sent  <-chan bool
}

// Caller holds WS.mu. An outage is paired with recovery only after a successful send.
func (s *Server) scheduleOfflineLocked(id int64) {
	if old := s.offline[id]; old != nil {
		if old.timer == nil {
			return
		}
		old.timer.Stop()
	}
	alert := new(offlineAlert)
	s.offline[id] = alert
	alert.timer = time.AfterFunc(s.offlineGrace, func() {
		s.gate.Lock()
		defer s.gate.Unlock()
		node, err := s.store.GetNode(id)
		s.WS.mu.Lock()
		defer s.WS.mu.Unlock()
		if s.offline[id] != alert {
			return
		}
		if err != nil || !node.Enabled || s.WS.peers[id] != nil {
			delete(s.offline, id)
			return
		}
		alert.timer = nil
		alert.sent = s.notifyEvent("host_offline", fmt.Sprintf("node:%d", id), "OrbisHub host offline",
			fmt.Sprintf("Host %s (#%d) disconnected.", node.Name, id), -1)
	})
}

func (s *Server) hostHelloLocked(id int64) {
	alert := s.offline[id]
	if alert == nil {
		return
	}
	delete(s.offline, id)
	if alert.timer != nil {
		alert.timer.Stop()
		return
	}
	go func() {
		if <-alert.sent {
			s.notifyEvent("host_online", fmt.Sprintf("node:%d", id), "OrbisHub host online",
				fmt.Sprintf("Host #%d reconnected.", id), 0)
		}
	}()
}

func (s *Server) resetOfflineAlerts() {
	s.WS.mu.Lock()
	defer s.WS.mu.Unlock()
	for id, alert := range s.offline {
		if alert.timer != nil {
			alert.timer.Stop()
		}
		delete(s.offline, id)
	}
}

func (s *Server) clearOfflineAlert(id int64) {
	s.WS.mu.Lock()
	defer s.WS.mu.Unlock()
	if alert := s.offline[id]; alert != nil {
		if alert.timer != nil {
			alert.timer.Stop()
		}
		delete(s.offline, id)
	}
}

func (s *Server) checkLatencyAlert(node model.Node, res model.NodeLatency, cfg model.TelegramConfig) {
	if !eventEnabled(cfg, "latency_alert") {
		return
	}
	for _, point := range res.Points {
		if !point.OK || point.LatencyMs >= int64(cfg.LatencyThresholdMs) || point.LossPct >= float64(cfg.LossThresholdPct) {
			s.notifyEvent("latency_alert", fmt.Sprintf("node:%d", node.ID), "OrbisHub latency alert",
				fmt.Sprintf("Host %s, probe %s: ok=%t, latency %d ms, loss %.1f%%.", node.Name, point.Name, point.OK, point.LatencyMs, point.LossPct), time.Duration(cfg.CooldownMinutes)*time.Minute)
			return
		}
	}
}

func (s *Server) checkScheduledAlerts(now time.Time, nodes []model.Node) error {
	settings, err := s.store.GetAll()
	if err != nil {
		return err
	}
	cfg := settings.Telegram
	if !cfg.Enabled || (!cfg.Events.QuotaAlert && !cfg.Events.ExpiryAlert) {
		return nil
	}
	quota := func(key, name string, used, limit int64) {
		if !cfg.Events.QuotaAlert || limit <= 0 {
			return
		}
		// Round up the threshold in bytes without multiplying two large integers.
		pct := int64(cfg.QuotaThresholdPct)
		threshold := limit/100*pct + (limit%100*pct+99)/100
		if used < threshold {
			return
		}
		level, title := "warn", "OrbisHub traffic quota warning"
		if used >= limit {
			level, title = "full", "OrbisHub traffic quota exhausted"
		}
		s.notifyEvent("quota_alert", key+":"+level, title,
			fmt.Sprintf("%s (%s) consumed %d of %d bytes.", name, key, used, limit), 24*time.Hour)
	}
	expiry := func(key, name string, at time.Time) {
		if cfg.Events.ExpiryAlert && at.After(now) && !at.After(now.Add(7*24*time.Hour)) {
			s.notifyEvent("expiry_alert", key, "OrbisHub expiration reminder",
				fmt.Sprintf("%s (%s) expires at %s.", name, key, at.UTC().Format(time.RFC3339)), 24*time.Hour)
		}
	}
	for _, n := range nodes {
		if !n.Enabled {
			continue
		}
		key := fmt.Sprintf("node:%d", n.ID)
		quota(key, n.Name, n.TrafficUsed, n.TrafficLimit)
		if n.ExpireAt != nil {
			expiry(key, n.Name, *n.ExpireAt)
		}
	}
	users, err := s.store.ListUsers()
	if err != nil {
		return err
	}
	for _, u := range users {
		status := u.Status(now.Unix())
		if status != "active" && status != "exhausted" {
			continue
		}
		key := fmt.Sprintf("user:%d", u.ID)
		quota(key, u.Username, u.TrafficUsed, u.TrafficLimit)
		if status == "active" && u.ExpireAt > 0 {
			expiry(key, u.Username, time.Unix(u.ExpireAt, 0))
		}
	}
	if !cfg.Events.ExpiryAlert {
		return nil
	}
	certs, err := s.store.ListCertificates()
	if err != nil {
		return err
	}
	for _, cert := range certs {
		expiry(fmt.Sprintf("cert:%d", cert.ID), cert.Name, time.Unix(cert.NotAfter, 0))
	}
	return nil
}
