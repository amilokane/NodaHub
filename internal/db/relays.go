package db

import (
	"encoding/json"
	"time"

	"github.com/nodahub/nodahub/internal/model"
)

const relayCols = `id,name,mode,entry_inbound_id,exit_type,exit_inbound_id,exit_external_id,tags,enabled,sort_order,remark,created_at,updated_at`

func scanRelay(row interface{ Scan(...any) error }) (model.Relay, error) {
	var r model.Relay
	var tags string
	err := row.Scan(&r.ID, &r.Name, &r.Mode, &r.EntryInboundID, &r.ExitType, &r.ExitInboundID,
		&r.ExitExternalID, &tags, &r.Enabled, &r.SortOrder, &r.Remark, &r.CreatedAt, &r.UpdatedAt)
	if err == nil {
		err = json.Unmarshal([]byte(tags), &r.Tags)
	}
	return r, err
}

func (s *Store) listRelays(filter string, args ...any) ([]model.Relay, error) {
	rows, err := s.DB.Query(`SELECT `+relayCols+` FROM relays `+filter+` ORDER BY sort_order,id`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []model.Relay{}
	for rows.Next() {
		r, err := scanRelay(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func (s *Store) ListRelays() ([]model.Relay, error) { return s.listRelays("") }

func (s *Store) ListNodeDetours(nodeID int64, kernelType string) ([]model.Relay, error) {
	return s.listRelays(`WHERE mode='server_detour' AND enabled AND entry_inbound_id IN
		(SELECT id FROM inbounds WHERE enabled AND node_id=? AND kernel_type=?)`, nodeID, kernelType)
}

func (s *Store) DetourEntriesForExternal(id int64) ([]model.Inbound, error) {
	return s.listInbounds(`WHERE id IN (SELECT entry_inbound_id FROM relays
		WHERE enabled AND mode='server_detour' AND exit_type='external' AND exit_external_id=?)`, id)
}

func (s *Store) DetourEntriesForInbound(id int64) ([]model.Inbound, error) {
	return s.listInbounds(`WHERE id IN (SELECT entry_inbound_id FROM relays
		WHERE enabled AND mode='server_detour' AND exit_inbound_id=?)`, id)
}

func (s *Store) DetourEntriesForNode(id int64) ([]model.Inbound, error) {
	return s.listInbounds(`WHERE id IN (SELECT entry_inbound_id FROM relays
		WHERE enabled AND mode='server_detour' AND exit_inbound_id IN
		(SELECT id FROM inbounds WHERE node_id=?))`, id)
}

func (s *Store) DetourConflict(entryID, exceptRelayID int64) (bool, error) {
	var conflict bool
	err := s.DB.QueryRow(`SELECT EXISTS(SELECT 1 FROM relays
		WHERE enabled AND mode='server_detour' AND entry_inbound_id=? AND id<>?)`, entryID, exceptRelayID).Scan(&conflict)
	return conflict, err
}

func (s *Store) GetRelay(id int64) (model.Relay, error) {
	return scanRelay(s.DB.QueryRow(`SELECT `+relayCols+` FROM relays WHERE id=?`, id))
}

func (s *Store) CreateRelay(r model.Relay) (model.Relay, error) {
	now := time.Now().UTC()
	return scanRelay(s.DB.QueryRow(`INSERT INTO relays
		(name,mode,entry_inbound_id,exit_type,exit_inbound_id,exit_external_id,tags,enabled,sort_order,remark,created_at,updated_at)
		VALUES(?,?,?,?,?,?,?,?,?,?,?,?) RETURNING `+relayCols,
		r.Name, r.Mode, r.EntryInboundID, r.ExitType, r.ExitInboundID, r.ExitExternalID,
		encodeTags(r.Tags), r.Enabled, r.SortOrder, r.Remark, now, now))
}

func (s *Store) UpdateRelay(r model.Relay) error {
	return affected(s.DB.Exec(`UPDATE relays SET name=?,mode=?,entry_inbound_id=?,exit_type=?,exit_inbound_id=?,
		exit_external_id=?,tags=?,enabled=?,sort_order=?,remark=?,updated_at=? WHERE id=?`,
		r.Name, r.Mode, r.EntryInboundID, r.ExitType, r.ExitInboundID, r.ExitExternalID,
		encodeTags(r.Tags), r.Enabled, r.SortOrder, r.Remark, time.Now().UTC(), r.ID))
}

func (s *Store) DeleteRelay(id int64) error {
	return affected(s.DB.Exec(`DELETE FROM relays WHERE id=?`, id))
}
