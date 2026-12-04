package db

import (
	"encoding/json"
	"time"

	"github.com/nodahub/nodahub/internal/model"
)

const externalNodeCols = `id,name,protocol,host,port,config_json,raw_uri,tags,enabled,sort_order,remark,created_at,updated_at`

func encodeTags(tags []string) string {
	if tags == nil {
		return "[]"
	}
	data, _ := json.Marshal(tags)
	return string(data)
}

func scanExternalNode(row interface{ Scan(...any) error }) (model.ExternalNode, error) {
	var n model.ExternalNode
	var tags string
	err := row.Scan(&n.ID, &n.Name, &n.Protocol, &n.Host, &n.Port, &n.ConfigJSON,
		&n.RawURI, &tags, &n.Enabled, &n.SortOrder, &n.Remark, &n.CreatedAt, &n.UpdatedAt)
	if err == nil {
		err = json.Unmarshal([]byte(tags), &n.Tags)
	}
	return n, err
}

func (s *Store) ListExternalNodes() ([]model.ExternalNode, error) {
	rows, err := s.DB.Query(`SELECT ` + externalNodeCols + ` FROM external_nodes ORDER BY sort_order,id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []model.ExternalNode{}
	for rows.Next() {
		n, err := scanExternalNode(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, n)
	}
	return out, rows.Err()
}

func (s *Store) GetExternalNode(id int64) (model.ExternalNode, error) {
	return scanExternalNode(s.DB.QueryRow(`SELECT `+externalNodeCols+` FROM external_nodes WHERE id=?`, id))
}

func (s *Store) CreateExternalNode(n model.ExternalNode) (model.ExternalNode, error) {
	rows, err := s.CreateExternalNodes([]model.ExternalNode{n})
	if err != nil {
		return model.ExternalNode{}, err
	}
	return rows[0], nil
}

// CreateExternalNodes commits all successfully parsed subscription entries together.
func (s *Store) CreateExternalNodes(nodes []model.ExternalNode) ([]model.ExternalNode, error) {
	tx, err := s.DB.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	stmt, err := tx.Prepare(`INSERT INTO external_nodes
		(name,protocol,host,port,config_json,raw_uri,tags,enabled,sort_order,remark,created_at,updated_at)
		VALUES(?,?,?,?,?,?,?,?,?,?,?,?) RETURNING ` + externalNodeCols)
	if err != nil {
		return nil, err
	}
	defer stmt.Close()
	now := time.Now().UTC()
	out := make([]model.ExternalNode, 0, len(nodes))
	for _, n := range nodes {
		row, err := scanExternalNode(stmt.QueryRow(n.Name, n.Protocol, n.Host, n.Port, n.ConfigJSON,
			n.RawURI, encodeTags(n.Tags), n.Enabled, n.SortOrder, n.Remark, now, now))
		if err != nil {
			return nil, err
		}
		out = append(out, row)
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return out, nil
}

func (s *Store) UpdateExternalNode(n model.ExternalNode) error {
	return affected(s.DB.Exec(`UPDATE external_nodes SET name=?,protocol=?,host=?,port=?,config_json=?,
		raw_uri=?,tags=?,enabled=?,sort_order=?,remark=?,updated_at=? WHERE id=?`,
		n.Name, n.Protocol, n.Host, n.Port, n.ConfigJSON, n.RawURI, encodeTags(n.Tags),
		n.Enabled, n.SortOrder, n.Remark, time.Now().UTC(), n.ID))
}

func (s *Store) DeleteExternalNode(id int64) error {
	return affected(s.DB.Exec(`DELETE FROM external_nodes WHERE id=?`, id))
}
