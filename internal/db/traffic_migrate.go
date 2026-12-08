package db

import (
	"database/sql"

	"github.com/orbishub/orbishub/internal/crypto"
)

// Shared-password ciphers cannot revoke individual subscribers. Convert existing
// managed listeners and replace their shared key in the same transaction.
// External nodes are managed by their owners and keep their original method.
func migrateSharedPasswords(tx *sql.Tx) error {
	rows, err := tx.Query(`SELECT id FROM inbounds WHERE protocol='shadowsocks'
 AND json_extract(config_json,'$.ss_method') IN ('aes-128-gcm','aes-256-gcm','chacha20-ietf-poly1305','xchacha20-ietf-poly1305','2022-blake3-chacha20-poly1305')`)
	if err != nil {
		return err
	}
	var ids []int64
	for rows.Next() {
		var id int64
		if err = rows.Scan(&id); err != nil {
			rows.Close()
			return err
		}
		ids = append(ids, id)
	}
	if err = rows.Err(); err != nil {
		rows.Close()
		return err
	}
	if err = rows.Close(); err != nil {
		return err
	}
	for _, id := range ids {
		key, err := crypto.SS2022PSK(32)
		if err != nil {
			return err
		}
		if _, err = tx.Exec(`UPDATE inbounds SET config_json=json_set(config_json,'$.ss_method','2022-blake3-aes-256-gcm','$.server_password',?) WHERE id=?`, key, id); err != nil {
			return err
		}
	}
	return nil
}
