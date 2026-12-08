package db

import (
	"database/sql"
	"encoding/json"
	"strings"
	"time"

	"github.com/nodahub/nodahub/internal/model"
)

const auditSchema = `
CREATE TABLE IF NOT EXISTS audit_logs (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	actor TEXT NOT NULL,
	action TEXT NOT NULL,
	target TEXT NOT NULL DEFAULT '',
	client_ip TEXT NOT NULL DEFAULT '',
	user_agent TEXT NOT NULL DEFAULT '',
	status TEXT NOT NULL DEFAULT 'ok',
	detail TEXT NOT NULL DEFAULT '',
	created_at INTEGER NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_audit_created ON audit_logs(created_at DESC);
CREATE INDEX IF NOT EXISTS idx_audit_action ON audit_logs(action, created_at DESC);
`

func migrateAdminSecurityAndAudit(tx *sql.Tx) error {
	rows, err := tx.Query(`PRAGMA table_info(admins)`)
	if err != nil {
		return err
	}
	cols := make(map[string]bool)
	for rows.Next() {
		var cid int
		var name, typ string
		var notnull, pk int
		var dflt sql.NullString
		if err := rows.Scan(&cid, &name, &typ, &notnull, &dflt, &pk); err != nil {
			rows.Close()
			return err
		}
		cols[name] = true
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	rows.Close()

	alters := []struct {
		col string
		sql string
	}{
		{"totp_secret", `ALTER TABLE admins ADD COLUMN totp_secret TEXT NOT NULL DEFAULT ''`},
		{"totp_enabled", `ALTER TABLE admins ADD COLUMN totp_enabled INTEGER NOT NULL DEFAULT 0`},
		{"totp_recovery_hashes", `ALTER TABLE admins ADD COLUMN totp_recovery_hashes TEXT NOT NULL DEFAULT '[]'`},
	}
	for _, a := range alters {
		if !cols[a.col] {
			if _, err := tx.Exec(a.sql); err != nil {
				return err
			}
		}
	}
	_, err = tx.Exec(auditSchema)
	return err
}

func (s *Store) EnableAdminTOTP(id int64, secret string, recoveryHashes []string) error {
	if recoveryHashes == nil {
		recoveryHashes = []string{}
	}
	raw, err := json.Marshal(recoveryHashes)
	if err != nil {
		return err
	}
	return affected(s.DB.Exec(
		`UPDATE admins SET totp_secret=?, totp_enabled=1, totp_recovery_hashes=? WHERE id=?`,
		secret, string(raw), id,
	))
}

func (s *Store) DisableAdminTOTP(id int64) error {
	return affected(s.DB.Exec(
		`UPDATE admins SET totp_secret='', totp_enabled=0, totp_recovery_hashes='[]' WHERE id=?`,
		id,
	))
}

func (s *Store) UpdateAdminRecoveryHashes(id int64, hashes []string) error {
	if hashes == nil {
		hashes = []string{}
	}
	raw, err := json.Marshal(hashes)
	if err != nil {
		return err
	}
	return affected(s.DB.Exec(
		`UPDATE admins SET totp_recovery_hashes=? WHERE id=?`,
		string(raw), id,
	))
}

func (s *Store) AddAuditLog(entry model.AuditLog) error {
	if entry.CreatedAt == 0 {
		entry.CreatedAt = time.Now().Unix()
	}
	if entry.Status == "" {
		entry.Status = "ok"
	}
	_, err := s.DB.Exec(
		`INSERT INTO audit_logs(actor,action,target,client_ip,user_agent,status,detail,created_at) VALUES(?,?,?,?,?,?,?,?)`,
		entry.Actor, entry.Action, entry.Target, entry.ClientIP, entry.UserAgent, entry.Status, entry.Detail, entry.CreatedAt,
	)
	return err
}

func (s *Store) ListAuditLogs(limit int, action, query string) ([]model.AuditLog, error) {
	if limit <= 0 {
		limit = 50
	}
	if limit > 200 {
		limit = 200
	}
	var where []string
	var args []any
	if a := strings.TrimSpace(action); a != "" {
		where = append(where, `action = ?`)
		args = append(args, a)
	}
	if q := strings.TrimSpace(query); q != "" {
		like := "%" + q + "%"
		where = append(where, `(actor LIKE ? OR action LIKE ? OR target LIKE ? OR client_ip LIKE ? OR detail LIKE ?)`)
		args = append(args, like, like, like, like, like)
	}
	stmt := `SELECT id,actor,action,target,client_ip,user_agent,status,detail,created_at FROM audit_logs`
	if len(where) > 0 {
		stmt += ` WHERE ` + strings.Join(where, " AND ")
	}
	stmt += ` ORDER BY created_at DESC, id DESC LIMIT ?`
	args = append(args, limit)
	rows, err := s.DB.Query(stmt, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []model.AuditLog{}
	for rows.Next() {
		var item model.AuditLog
		if err := rows.Scan(&item.ID, &item.Actor, &item.Action, &item.Target, &item.ClientIP, &item.UserAgent, &item.Status, &item.Detail, &item.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, item)
	}
	return out, rows.Err()
}

func (s *Store) PruneAuditLogs(beforeUnix int64) error {
	_, err := s.DB.Exec(`DELETE FROM audit_logs WHERE created_at < ?`, beforeUnix)
	return err
}
