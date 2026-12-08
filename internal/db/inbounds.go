package db

import (
	"github.com/orbishub/orbishub/internal/model"

	"time"
)

const inCols = `id,node_id,kernel_type,name,protocol,listen,port,share_host,share_port,cert_id,config_json,enabled,sort_order,created_at,updated_at`

func scanInbound(row interface{ Scan(...any) error }) (i model.Inbound, e error) {
	e = row.Scan(&i.ID, &i.NodeID, &i.KernelType, &i.Name, &i.Protocol, &i.Listen, &i.Port, &i.ShareHost, &i.SharePort, &i.CertID, &i.ConfigJSON, &i.Enabled, &i.SortOrder, &i.CreatedAt, &i.UpdatedAt)
	return
}
func (s *Store) listInbounds(filter string, args ...any) ([]model.Inbound, error) {
	rows, e := s.DB.Query(`SELECT `+inCols+` FROM inbounds `+filter+` ORDER BY sort_order,id`, args...)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	out := []model.Inbound{}
	for rows.Next() {
		v, e := scanInbound(rows)
		if e != nil {
			return nil, e
		}
		out = append(out, v)
	}
	return out, rows.Err()
}
func (s *Store) ListAllInbounds() ([]model.Inbound, error) { return s.listInbounds("") }
func (s *Store) ListInboundsByNode(id int64) ([]model.Inbound, error) {
	return s.listInbounds("WHERE node_id=?", id)
}
func (s *Store) GetInbound(id int64) (model.Inbound, error) {
	return scanInbound(s.DB.QueryRow(`SELECT `+inCols+` FROM inbounds WHERE id=?`, id))
}
func (s *Store) CreateInbound(i model.Inbound) (model.Inbound, error) {
	now := time.Now().UTC()
	r, e := s.DB.Exec(`INSERT INTO inbounds(node_id,kernel_type,name,protocol,listen,port,share_host,share_port,cert_id,config_json,enabled,sort_order,created_at,updated_at) VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?)`, i.NodeID, i.KernelType, i.Name, i.Protocol, i.Listen, i.Port, i.ShareHost, i.SharePort, i.CertID, i.ConfigJSON, i.Enabled, i.SortOrder, now, now)
	if e != nil {
		return i, e
	}
	id, e := r.LastInsertId()
	if e != nil {
		return i, e
	}
	return s.GetInbound(id)
}
func (s *Store) UpdateInbound(i model.Inbound) error {
	return affected(s.DB.Exec(`UPDATE inbounds SET kernel_type=?,name=?,protocol=?,listen=?,port=?,share_host=?,share_port=?,cert_id=?,config_json=?,enabled=?,sort_order=?,updated_at=? WHERE id=? AND node_id=?`, i.KernelType, i.Name, i.Protocol, i.Listen, i.Port, i.ShareHost, i.SharePort, i.CertID, i.ConfigJSON, i.Enabled, i.SortOrder, time.Now().UTC(), i.ID, i.NodeID))
}
func (s *Store) DeleteInbound(id int64) error {
	return s.deleteAndPruneUserPolicies("DELETE FROM inbounds WHERE id=?", id)
}
func (s *Store) ListCertificatesByIDs(ids []int64) ([]model.Certificate, error) {
	out := []model.Certificate{}
	seen := map[int64]bool{}
	for _, id := range ids {
		if seen[id] {
			continue
		}
		seen[id] = true
		c, e := s.GetCertificate(id)
		if e != nil {
			return nil, e
		}
		out = append(out, c)
	}
	return out, nil
}
func (s *Store) AuthorizedUsers(n model.Node, ins []model.Inbound) (map[int64][]model.User, error) {
	us, e := s.queryUsers(`SELECT ` + userCols + `,0,0,NULL FROM users ORDER BY id`)
	if e != nil {
		return nil, e
	}
	out := map[int64][]model.User{}
	now := time.Now().Unix()
	for _, u := range us {
		if u.Status(now) != "active" {
			continue
		}
		for _, i := range ins {
			if model.PolicyAllows(u.Policy, n, i) {
				out[i.ID] = append(out[i.ID], u)
			}
		}
	}
	return out, nil
}
