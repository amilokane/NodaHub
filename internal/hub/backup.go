package hub

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"

	"github.com/nodahub/nodahub/internal/db"
	"github.com/nodahub/nodahub/internal/model"
)

func (s *Server) exportBackup(w http.ResponseWriter, r *http.Request) {
	b, err := s.store.ExportBackup(r.Context())
	if err != nil {
		result(w, nil, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="nodahub-backup-%s.json"`, b.ExportedAt.Format("20060102-150405")))
	reply(w, http.StatusOK, b)
}

func validateBackupSettings(settings map[string]string) error {
	for k, v := range settings {
		var valid bool
		switch k {
		case "sub_path":
			valid = validateSubPath(v) == nil
		case "default_theme":
			valid = v == "dark" || v == "light" || v == "system"
		case "hub_public_url":
			valid = v == "" || publicURLPattern.MatchString(v)
		case "traffic_retention_days":
			n, err := strconv.Atoi(v)
			valid = err == nil && n >= 0
		case "latency_targets":
			var targets []model.LatencyTarget
			valid = json.Unmarshal([]byte(v), &targets) == nil && targets != nil && validateLatencyTargets(targets) == nil
		case "telegram_config":
			config := model.DefaultTelegramConfig()
			target := &config
			valid = json.Unmarshal([]byte(v), &target) == nil && target != nil && target.Validate() == nil
		default:
			continue
		}
		if !valid {
			return fmt.Errorf("%w: invalid setting %s", db.ErrInvalidBackup, k)
		}
	}
	return nil
}

func (s *Server) restoreBackup(w http.ResponseWriter, r *http.Request) {
	const maxSize = 16 << 20
	if r.ContentLength > maxSize {
		fail(w, http.StatusRequestEntityTooLarge, "backup exceeds 16 MiB")
		return
	}
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxSize))
	decoder.UseNumber()
	decoder.DisallowUnknownFields()
	var b db.Backup
	err := decoder.Decode(&b)
	if err == nil {
		err = decoder.Decode(new(any))
		if err == io.EOF {
			err = nil
		} else if err == nil {
			err = db.ErrInvalidBackup
		}
	}
	if err != nil {
		var sizeErr *http.MaxBytesError
		if errors.As(err, &sizeErr) {
			fail(w, http.StatusRequestEntityTooLarge, "backup exceeds 16 MiB")
		} else {
			fail(w, http.StatusBadRequest, "invalid backup JSON")
		}
		return
	}
	if b.Data == nil {
		fail(w, http.StatusBadRequest, "missing backup data")
		return
	}
	if err := validateBackupSettings(b.Data.Settings); err != nil {
		fail(w, http.StatusBadRequest, err.Error())
		return
	}
	err = s.installBackup(r.Context(), &b)
	if errors.Is(err, db.ErrInvalidBackup) {
		fail(w, http.StatusBadRequest, err.Error())
		return
	}
	if err != nil {
		result(w, nil, err)
		return
	}
	reply(w, http.StatusOK, map[string]any{"status": "ok", "counts": b.Data.Counts()})
}

func (s *Server) installBackup(ctx context.Context, b *db.Backup) error {
	// Certificate renewal may hold certMu before inboundMu.
	s.certMu.Lock()
	defer s.certMu.Unlock()
	s.settingsMu.Lock()
	defer s.settingsMu.Unlock()
	s.gate.Lock()
	defer s.gate.Unlock()
	s.inboundMu.Lock()
	defer s.inboundMu.Unlock()
	if err := s.store.RestoreBackup(ctx, b); err != nil {
		return err
	}
	s.restoreEpoch.Add(1)
	s.WS.mu.Lock()
	for id, p := range s.WS.peers {
		s.WS.drop(id, p)
	}
	clear(s.WS.latency)
	s.WS.mu.Unlock()
	s.resetOfflineAlerts()
	return nil
}
