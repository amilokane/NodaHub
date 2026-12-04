package db

import (
	"encoding/json"
	"github.com/google/uuid"
	"github.com/nodahub/nodahub/internal/crypto"
	"github.com/nodahub/nodahub/internal/model"
	"time"
)

const userCols = `id,username,sub_token,uuid,password,enabled,traffic_limit,traffic_used,upload_used,download_used,reset_day,last_reset_at,expire_at,policy_json,remark,created_at,updated_at`

const usersWithPulls = `SELECT users.` + userCols + `, count(p.user_id), count(DISTINCT p.client_ip)
	FROM users LEFT JOIN sub_pull_logs p ON p.user_id = users.id AND p.format <> 'portal'
	AND p.pulled_at >= unixepoch('now','-24 hours')`

type scanner interface{ Scan(...any) error }

func scanUser(r scanner) (u model.User, e error) {
	var p string
	e = r.Scan(&u.ID, &u.Username, &u.SubToken, &u.UUID, &u.Password, &u.Enabled, &u.TrafficLimit, &u.TrafficUsed, &u.UploadUsed, &u.DownloadUsed, &u.ResetDay, &u.LastResetAt, &u.ExpireAt, &p, &u.Remark, &u.CreatedAt, &u.UpdatedAt, &u.PullCount24h, &u.UniqueIPs24h)
	if e == nil {
		e = json.Unmarshal([]byte(p), &u.Policy)
	}
	return
}
func (s *Store) GetUser(id int64) (model.User, error) {
	return scanUser(s.DB.QueryRow(usersWithPulls+` WHERE users.id=? GROUP BY users.id`, id))
}
func (s *Store) UserByToken(t string) (model.User, error) {
	return scanUser(s.DB.QueryRow(`SELECT `+userCols+`,0,0 FROM users WHERE sub_token=?`, t))
}
func (s *Store) ListUsers() ([]model.User, error) {
	return s.queryUsers(usersWithPulls + ` GROUP BY users.id ORDER BY users.id`)
}
func (s *Store) queryUsers(query string) ([]model.User, error) {
	r, e := s.DB.Query(query)
	if e != nil {
		return nil, e
	}
	defer r.Close()
	out := []model.User{}
	for r.Next() {
		u, e := scanUser(r)
		if e != nil {
			return nil, e
		}
		out = append(out, u)
	}
	return out, r.Err()
}
func (s *Store) SaveUser(u model.User) (model.User, error) {
	p, e := json.Marshal(u.Policy)
	if e != nil {
		return u, e
	}
	now := time.Now().UTC()
	if u.ID == 0 {
		if u.UUID == "" {
			u.UUID = uuid.NewString()
		}
		if u.Password == "" {
			u.Password = crypto.RandomHex(16)
		}
		r, e := s.DB.Exec(`INSERT INTO users(username,sub_token,uuid,password,enabled,traffic_limit,reset_day,expire_at,policy_json,remark,created_at,updated_at) VALUES(?,?,?,?,?,?,?,?,?,?,?,?)`, u.Username, crypto.RandomHex(32), u.UUID, u.Password, u.Enabled, u.TrafficLimit, u.ResetDay, u.ExpireAt, string(p), u.Remark, now, now)
		if e != nil {
			return u, e
		}
		u.ID, e = r.LastInsertId()
		if e != nil {
			return u, e
		}
	} else {
		e = affected(s.DB.Exec(`UPDATE users SET username=?,uuid=?,password=?,enabled=?,traffic_limit=?,reset_day=?,expire_at=?,policy_json=?,remark=?,updated_at=? WHERE id=?`, u.Username, u.UUID, u.Password, u.Enabled, u.TrafficLimit, u.ResetDay, u.ExpireAt, string(p), u.Remark, now, u.ID))
		if e != nil {
			return u, e
		}
	}
	return s.GetUser(u.ID)
}
func (s *Store) DeleteUser(id int64) error {
	return affected(s.DB.Exec(`DELETE FROM users WHERE id=?`, id))
}
func (s *Store) ResetUserToken(id int64) error {
	return affected(s.DB.Exec(`UPDATE users SET sub_token=?,updated_at=? WHERE id=?`, crypto.RandomHex(32), time.Now().UTC(), id))
}
func (s *Store) ResetUserTraffic(id int64) error {
	return affected(s.DB.Exec(`UPDATE users SET traffic_used=0,upload_used=0,download_used=0,updated_at=? WHERE id=?`, time.Now().UTC(), id))
}
