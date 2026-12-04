package db

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/nodahub/nodahub/internal/kernel"
	"github.com/nodahub/nodahub/internal/model"
	"github.com/nodahub/nodahub/internal/sub"
	"github.com/nodahub/nodahub/internal/version"
	"modernc.org/sqlite"
	sqlite3 "modernc.org/sqlite/lib"
)

const BackupFormat = "nodahub-backup"

var ErrInvalidBackup = errors.New("invalid backup")

type Backup struct {
	Format        string         `json:"format"`
	SchemaVersion int            `json:"schema_version"`
	AppVersion    string         `json:"app_version"`
	ExportedAt    time.Time      `json:"exported_at"`
	Counts        map[string]int `json:"counts"`
	Data          *BackupData    `json:"data"`
}

// Rows use SQLite column names and types. The decoder uses json.Number to
// retain all 64 bits of IDs and traffic counters in a JSON round trip.
type BackupRow map[string]any

type BackupData struct {
	Settings      map[string]string `json:"settings"`
	Certificates  []BackupRow       `json:"certificates"`
	Nodes         []BackupRow       `json:"nodes"`
	Inbounds      []BackupRow       `json:"inbounds"`
	Users         []BackupRow       `json:"users"`
	Templates     []BackupRow       `json:"sub_templates"`
	ExternalNodes []BackupRow       `json:"external_nodes"`
	Relays        []BackupRow       `json:"relays"`
}
type backupTable struct {
	name, columns string
	rows          *[]BackupRow
}

// SQL identifiers always come from this allowlist, never from the upload.
func (d *BackupData) tables() []backupTable {
	return []backupTable{
		{"certificates", "id,name,domain,san_domains,provider,acme_challenge,acme_email,dns_config_json,cert_pem,key_pem,not_after,auto_renew,last_error,created_at,updated_at", &d.Certificates},
		{"nodes", nodeColumns, &d.Nodes},
		{"inbounds", inCols, &d.Inbounds},
		{"users", userCols, &d.Users},
		{"sub_templates", templateCols, &d.Templates},
		{"external_nodes", externalNodeCols, &d.ExternalNodes},
		{"relays", relayCols, &d.Relays},
	}
}
func (d *BackupData) Counts() map[string]int {
	counts := make(map[string]int)
	for _, table := range d.tables() {
		counts[table.name] = len(*table.rows)
	}
	return counts
}
func (s *Store) ExportBackup(ctx context.Context) (*Backup, error) {
	tx, err := s.DB.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	data := BackupData{Settings: make(map[string]string)}
	rows, err := tx.QueryContext(ctx, "SELECT key,value FROM settings")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var key, value string
		if err := rows.Scan(&key, &value); err != nil {
			return nil, err
		}
		data.Settings[key] = value
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for _, table := range data.tables() {
		if err := exportRows(ctx, tx, table); err != nil {
			return nil, err
		}
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return &Backup{Format: BackupFormat, SchemaVersion: SchemaVersion, AppVersion: version.Version, ExportedAt: time.Now().UTC(), Counts: data.Counts(), Data: &data}, nil
}
func exportRows(ctx context.Context, tx *sql.Tx, table backupTable) error {
	rows, err := tx.QueryContext(ctx, "SELECT "+table.columns+" FROM "+table.name+" ORDER BY id")
	if err != nil {
		return err
	}
	defer rows.Close()
	columns := strings.Split(table.columns, ",")
	values, ptrs := make([]any, len(columns)), make([]any, len(columns))
	for i := range values {
		ptrs[i] = &values[i]
	}
	*table.rows = []BackupRow{}
	for rows.Next() {
		if err := rows.Scan(ptrs...); err != nil {
			return err
		}
		row := make(BackupRow, len(columns))
		for i, col := range columns {
			if t, ok := values[i].(time.Time); ok {
				row[col] = t.UTC().Format(time.RFC3339Nano)
			} else {
				row[col] = values[i]
			}
		}
		*table.rows = append(*table.rows, row)
	}
	return rows.Err()
}
func invalidField(table, field string) error {
	return fmt.Errorf("%w: invalid %s.%s", ErrInvalidBackup, table, field)
}
func backupInteger(value any) (int64, bool) {
	switch v := value.(type) {
	case int64:
		return v, true
	case json.Number:
		n, err := v.Int64()
		return n, err == nil
	default:
		return 0, false
	}
}

// SQLite affinity permits arbitrary text in integer and datetime columns.
// Validate every required column before binding it to an INSERT.
func validBackupValue(col string, value any) bool {
	if value == nil {
		switch col {
		case "cert_id", "exit_inbound_id", "exit_external_id", "last_seen_at", "last_reset_at":
			return true
		default:
			return false
		}
	}
	n, integer := backupInteger(value)
	switch col {
	case "id", "node_id", "cert_id", "entry_inbound_id", "exit_inbound_id", "exit_external_id":
		return integer && n > 0 && n < math.MaxInt64
	case "port", "share_port":
		return integer && n >= 0 && n <= 65535 && (n > 0 || col == "share_port")
	case "auto_renew", "enabled", "is_default":
		return integer && (n == 0 || n == 1)
	case "traffic_limit", "traffic_used", "upload_used", "download_used", "not_after", "expire_at", "reset_day":
		return integer && n >= 0 && (col != "reset_day" || n <= 31)
	case "sort_order":
		return integer
	}
	s, ok := value.(string)
	if !ok {
		return false
	}
	switch col {
	case "created_at", "updated_at", "last_seen_at", "last_reset_at":
		t, err := time.Parse(time.RFC3339Nano, s)
		return err == nil && !t.IsZero()
	case "uuid":
		_, err := uuid.Parse(s)
		return err == nil
	case "token", "username", "sub_token", "password", "domain", "protocol", "kernel_type", "host", "mode", "exit_type":
		return strings.TrimSpace(s) != ""
	case "config":
		var node *model.Node
		if json.Unmarshal([]byte(s), &node) != nil || node == nil {
			return false
		}
		return strings.TrimSpace(node.Name) != "" && node.TrafficLimit >= 0 && node.TrafficMultiplier >= 0 &&
			node.UploadUsed >= 0 && node.DownloadUsed >= 0 && node.TrafficUsed >= 0 && node.ResetDay >= 0 && node.ResetDay <= 31
	case "policy_json":
		var policy *model.AccessPolicy
		return json.Unmarshal([]byte(s), &policy) == nil && policy != nil && (policy.Mode == "all" || policy.Mode == "filtered")
	case "san_domains", "tags":
		var tags []string
		return json.Unmarshal([]byte(s), &tags) == nil && tags != nil
	case "dns_config_json":
		// Certificates created without DNS credentials can use an empty string.
		var credentials map[string]string
		return s == "" || json.Unmarshal([]byte(s), &credentials) == nil && credentials != nil
	case "config_json":
		var obj map[string]json.RawMessage
		return json.Unmarshal([]byte(s), &obj) == nil && obj != nil
	}
	return true
}

// Called after checking the types of every column in the row.
func validateBackupRow(table string, row BackupRow) error {
	switch table {
	case "sub_templates":
		if err := sub.ValidateTemplate(row["format"].(string), row["content"].(string)); err != nil {
			return invalidField(table, "template")
		}
	case "inbounds":
		a, ok := kernel.Default.Get(row["kernel_type"].(string))
		if !ok {
			return invalidField(table, "kernel_type")
		}
		port, _ := backupInteger(row["port"])
		enabled, _ := backupInteger(row["enabled"])
		in := model.Inbound{Protocol: row["protocol"].(string), ConfigJSON: row["config_json"].(string), Listen: row["listen"].(string), Port: int(port)}
		// Deleting a certificate disables the inbound and nulls its reference.
		// Permit that saved state while validating all protocol settings.
		if cert, ok := backupInteger(row["cert_id"]); ok || enabled == 0 {
			in.CertID = &cert
		}
		if err := a.ValidateInbound(in); err != nil {
			return invalidField(table, "configuration")
		}
	case "relays":
		external := row["exit_external_id"] != nil
		inbound := row["exit_inbound_id"] != nil
		if external == inbound {
			return invalidField(table, "exit")
		}
		if (row["exit_type"] == "external" && !external) || (row["exit_type"] == "inbound" && !inbound) {
			return invalidField(table, "exit_type")
		}
	}
	return nil
}

func (b *Backup) Validate() error {
	if b == nil || b.Format != BackupFormat || b.SchemaVersion != SchemaVersion || b.Data == nil || b.Data.Settings == nil {
		return ErrInvalidBackup
	}
	for key := range b.Data.Settings {
		if strings.TrimSpace(key) == "" {
			return invalidField("settings", "key")
		}
	}
	for _, table := range b.Data.tables() {
		if *table.rows == nil {
			return invalidField("data", table.name)
		}
		if b.Counts != nil {
			if n, ok := b.Counts[table.name]; !ok || n != len(*table.rows) {
				return invalidField("counts", table.name)
			}
		}
		cols := strings.Split(table.columns, ",")
		for _, row := range *table.rows {
			if len(row) != len(cols) {
				return invalidField("data", table.name)
			}
			for _, col := range cols {
				v, exists := row[col]
				if !exists || !validBackupValue(col, v) {
					return invalidField(table.name, col)
				}
			}
			if err := validateBackupRow(table.name, row); err != nil {
				return err
			}
		}
	}
	return nil
}
func (s *Store) RestoreBackup(ctx context.Context, b *Backup) error {
	if err := b.Validate(); err != nil {
		return err
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, name := range []string{"relays", "external_nodes", "inbounds", "node_kernels", "node_latency_latest", "node_latency_history", "traffic_hourly", "sub_pull_logs", "nodes", "certificates", "users", "sub_templates", "settings"} {
		if _, err := tx.ExecContext(ctx, "DELETE FROM "+name); err != nil {
			return err
		}
	}
	for k, v := range b.Data.Settings {
		if _, err := tx.ExecContext(ctx, "INSERT INTO settings(key,value) VALUES(?,?)", k, v); err != nil {
			return err
		}
	}
	for _, table := range b.Data.tables() {
		if err := restoreRows(ctx, tx, table); err != nil {
			return err
		}
	}
	return tx.Commit()
}
func restoreRows(ctx context.Context, tx *sql.Tx, table backupTable) error {
	// Explicit ID inserts advance sqlite_sequence to the restored maximum.
	if _, err := tx.ExecContext(ctx, "DELETE FROM sqlite_sequence WHERE name=?", table.name); err != nil {
		return err
	}
	cols := strings.Split(table.columns, ",")
	marks := strings.TrimSuffix(strings.Repeat("?,", len(cols)), ",")
	stmt, err := tx.PrepareContext(ctx, "INSERT INTO "+table.name+"("+table.columns+") VALUES("+marks+")")
	if err != nil {
		return err
	}
	defer stmt.Close()
	args := make([]any, len(cols))
	for _, row := range *table.rows {
		for i, col := range cols {
			args[i] = row[col]
			if n, ok := args[i].(json.Number); ok {
				args[i], _ = n.Int64()
			}
		}
		if _, err := stmt.ExecContext(ctx, args...); err != nil {
			var sqlErr *sqlite.Error
			if errors.As(err, &sqlErr) && sqlErr.Code()&0xff == sqlite3.SQLITE_CONSTRAINT {
				return fmt.Errorf("%w: conflicting data or missing reference in %s", ErrInvalidBackup, table.name)
			}
			return err
		}
	}
	return nil
}
