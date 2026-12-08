package hub

import (
	"github.com/orbishub/orbishub/internal/config"
	"github.com/orbishub/orbishub/internal/db"
	"github.com/orbishub/orbishub/internal/model"
	p "github.com/orbishub/orbishub/internal/protocol"
	"path/filepath"
	"testing"
	"time"
)

func TestResetAndRetention(t *testing.T) {
	d, e := db.Open(filepath.Join(t.TempDir(), "test.db"))
	if e != nil {
		t.Fatal(e)
	}
	defer d.Close()
	s := NewServer(config.HubConfig{}, d, nil)
	now := time.Date(2026, 6, 3, 12, 0, 0, 0, time.UTC)
	n, e := d.CreateNode(model.Node{ResetDay: 3})
	if e != nil {
		t.Fatal(e)
	}
	_, e = d.DB.Exec(`UPDATE nodes SET created_at='2026-05-01' WHERE id=?`, n.ID)
	if e != nil {
		t.Fatal(e)
	}
	_, e = d.DB.Exec(`INSERT INTO users(username,password,uuid,sub_token,reset_day,created_at,updated_at) VALUES('user','pw','uuid','token',3,'2026-05-01',CURRENT_TIMESTAMP)`)
	if e != nil {
		t.Fatal(e)
	}
	book := func(at time.Time) {
		t.Helper()
		_, e = d.BookTraffic(n.ID, []p.TrafficReportPayload{{UserIdentifier: "user", Upload: 30}}, at)
		if e != nil {
			t.Fatal(e)
		}
	}
	book(now.AddDate(-2, 0, 0))
	if e = s.resetMonthly(now); e != nil {
		t.Fatal(e)
	}
	check := func(want int64) {
		t.Helper()
		n, e := d.GetNode(n.ID)
		var u int64
		if e != nil {
			t.Fatal(e)
		}
		e = d.DB.QueryRow(`SELECT traffic_used FROM users`).Scan(&u)
		if e != nil || u != want || n.TrafficUsed != want {
			t.Fatal(u, n.TrafficUsed, e)
		}
	}
	check(0)
	book(now)
	if e = s.resetMonthly(now.Add(time.Hour)); e != nil {
		t.Fatal(e)
	}
	check(30)
	if e = s.pruneHistory(now); e != nil {
		t.Fatal(e)
	}
	var count int
	e = d.DB.QueryRow(`SELECT count(*) FROM traffic_hourly`).Scan(&count)
	if e != nil || count != 1 {
		t.Fatal(count, e)
	}
}

func TestMonthEndAndNewAccountReset(t *testing.T) {
	for _, year := range []int{2024, 2025} {
		last := time.Date(year, 3, 0, 12, 0, 0, 0, time.UTC)
		for _, tc := range []struct {
			created  time.Time
			resetDay int
			want     int64
		}{
			{last.AddDate(0, 0, -35), 31, 0},
			{last, 31, 100},
			{last.AddDate(0, 0, -2), 1, 100},
			{last.AddDate(0, 0, -35), 0, 100},
		} {
			d, err := db.Open(filepath.Join(t.TempDir(), "reset.db"))
			if err != nil {
				t.Fatal(err)
			}
			n, err := d.CreateNode(model.Node{Name: "edge", ResetDay: tc.resetDay, TrafficUsed: 100})
			if err != nil {
				t.Fatal(err)
			}
			u, err := d.CreateUser(model.User{Username: "alice", ResetDay: tc.resetDay})
			if err != nil {
				t.Fatal(err)
			}
			if _, err = d.DB.Exec("UPDATE nodes SET created_at=? WHERE id=?", tc.created, n.ID); err != nil {
				t.Fatal(err)
			}
			if _, err = d.DB.Exec("UPDATE users SET created_at=?,traffic_used=100 WHERE id=?", tc.created, u.ID); err != nil {
				t.Fatal(err)
			}
			if err = NewServer(config.HubConfig{}, d, nil).resetMonthly(last); err != nil {
				t.Fatal(err)
			}
			n, err = d.GetNode(n.ID)
			if err != nil {
				t.Fatal(err)
			}
			u, err = d.GetUser(u.ID)
			if err != nil {
				t.Fatal(err)
			}
			if err = d.Close(); err != nil {
				t.Fatal(err)
			}
			if u.TrafficUsed != tc.want || n.TrafficUsed != tc.want {
				t.Fatalf("%v %+v: user=%d node=%d", last, tc, u.TrafficUsed, n.TrafficUsed)
			}
		}
	}
}

func TestAuditRetentionWithTrafficPruningDisabled(t *testing.T) {
	d, err := db.Open(filepath.Join(t.TempDir(), "audit.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	s := NewServer(config.HubConfig{}, d, nil)
	now := time.Now().UTC().Truncate(time.Second)
	cutoff := now.AddDate(0, 0, -30).Unix()
	_, err = d.DB.Exec(`UPDATE settings SET value='0' WHERE key='traffic_retention_days';
		INSERT INTO users(id,username,sub_token,uuid,password,created_at,updated_at)
		VALUES(1,'test','token','uuid','pw',CURRENT_TIMESTAMP,CURRENT_TIMESTAMP)`)
	if err != nil {
		t.Fatal(err)
	}
	for _, ts := range []int64{cutoff - 1, cutoff, now.Unix()} {
		if _, err := d.DB.Exec(`INSERT INTO notification_logs(event_type,target_key,title,message,status,created_at)
			VALUES('test','test','test','message','sent',?)`, ts); err != nil {
			t.Fatal(err)
		}
		if _, err := d.DB.Exec(`INSERT INTO sub_pull_logs(user_id,client_ip,format,pulled_at)
			VALUES(1,'127.0.0.1','portal',?)`, ts); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.pruneHistory(now); err != nil {
		t.Fatal(err)
	}
	for _, query := range []string{
		`SELECT count(*),min(created_at) FROM notification_logs`,
		`SELECT count(*),min(pulled_at) FROM sub_pull_logs`,
	} {
		var count int
		var oldest int64
		if err := d.DB.QueryRow(query).Scan(&count, &oldest); err != nil || count != 2 || oldest != cutoff {
			t.Fatalf("%s: count=%d oldest=%d want=%d err=%v", query, count, oldest, cutoff, err)
		}
	}
}
