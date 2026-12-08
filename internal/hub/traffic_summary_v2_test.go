package hub_test

import (
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/orbishub/orbishub/internal/model"
)

func TestTrafficSummaryAll(t *testing.T) {
	f := setup(t)
	f.login("first-password", 200)

	type bucket struct{ Hour, Upload, Download int64 }
	type protocol struct {
		Protocol         string
		KernelType       string `json:"kernel_type"`
		Upload, Download int64
	}
	type summary struct {
		Range        string
		Series       []bucket
		Protocols    []protocol `json:"by_protocol"`
		Upload       int64      `json:"total_upload"`
		Download     int64      `json:"total_download"`
		PrevUpload   int64      `json:"prev_upload"`
		PrevDownload int64      `json:"prev_download"`
	}
	get := func(query string) summary {
		t.Helper()
		var v summary
		f.request("GET", "/api/traffic/summary?"+query, "", 200, &v)
		return v
	}
	if v := get("range=all"); v.Range != "all" || v.Protocols == nil || len(v.Protocols) != 0 || v.Series == nil || len(v.Series) != 0 {
		t.Fatalf("empty history: %+v", v)
	}

	var a, b model.Node
	f.request("POST", "/api/nodes", `{"name":"a"}`, 201, &a)
	f.request("POST", "/api/nodes", `{"name":"b"}`, 201, &b)
	inbound := func(node int64, kind string) int64 {
		t.Helper()
		in, err := f.store.CreateInbound(model.Inbound{NodeID: node, KernelType: kind, Protocol: "vless", Enabled: true})
		if err != nil {
			t.Fatal(err)
		}
		return in.ID
	}
	x1, x2, sb := inbound(a.ID, "xray"), inbound(b.ID, "xray"), inbound(b.ID, "singbox")
	insert := func(hour, node, user, in, upload, download int64) {
		t.Helper()
		_, err := f.store.DB.Exec(`INSERT INTO traffic_hourly(bucket_hour,node_id,user_id,inbound_id,upload,download) VALUES(?,?,?,?,?,?)`,
			hour, node, user, in, upload, download)
		if err != nil {
			t.Fatal(err)
		}
	}

	// Keep the 72-hour span entirely in old history to distinguish it from age.
	const hour = int64(3600)
	oldDay := time.Now().UTC().Truncate(24*time.Hour).AddDate(0, 0, -45).Unix()
	first := oldDay + 2*hour
	insert(first, a.ID, 1, x1, 1, 7)
	insert(first+hour, a.ID, 1, x1, 2, 3)
	insert(first+72*hour, a.ID, 1, x1, 4, 1)
	hourly := []bucket{{first, 1, 7}, {first + hour, 2, 3}, {first + 72*hour, 4, 1}}
	if v := get("range=all"); !slices.Equal(v.Series, hourly) {
		t.Fatalf("exactly 72 hours: got %+v, want %+v", v.Series, hourly)
	}

	insert(first+73*hour, b.ID, 1, x2, 3, 2)
	insert(first+73*hour, b.ID, 2, sb, 1, 40)
	insert(first+73*hour, b.ID, 0, 0, 20, 10)
	insert(first+73*hour, b.ID, 2, 99999, 4, 6)
	recent := time.Now().UTC().Truncate(time.Hour).Unix()
	insert(recent, b.ID, 2, sb, 2, 8)

	all := get("range=all")
	daily := []bucket{{oldDay, 3, 10}, {oldDay + 72*hour, 32, 59}, {recent - recent%86400, 2, 8}}
	wantProtocols := []protocol{{"vless", "singbox", 3, 48}, {"vless", "xray", 10, 13}}
	if all.Upload != 37 || all.Download != 77 || !slices.Equal(all.Series, daily) || !slices.Equal(all.Protocols, wantProtocols) {
		t.Fatalf("all history: got %+v, want buckets %+v and protocols %+v", all, daily, wantProtocols)
	}
	node := get(fmt.Sprintf("range=all&node_id=%d", a.ID))
	if !slices.Equal(node.Series, hourly) || !slices.Equal(node.Protocols, []protocol{{"vless", "xray", 7, 11}}) {
		t.Fatalf("node filter: %+v", node)
	}
	user := get("range=all&user_id=1")
	if !slices.Equal(user.Protocols, []protocol{{"vless", "xray", 10, 13}}) {
		t.Fatalf("user filter: %+v", user)
	}
	unattributed := get("range=all&user_id=0")
	if unattributed.Protocols == nil || len(unattributed.Protocols) != 0 || unattributed.Upload != 20 || unattributed.Download != 10 {
		t.Fatalf("unattributed traffic: %+v", unattributed)
	}
	for _, span := range []string{"24h", "7d", "30d"} {
		v := get("range=" + span)
		if v.Range != span || !slices.Equal(v.Series, []bucket{{recent, 2, 8}}) || !slices.Equal(v.Protocols, []protocol{{"vless", "singbox", 2, 8}}) {
			t.Fatalf("range %s: %+v", span, v)
		}
	}
	insert(recent-25*hour, b.ID, 2, sb, 5, 15)
	if v := get("range=24h"); v.PrevUpload != 5 || v.PrevDownload != 15 || v.Upload != 2 || v.Download != 8 {
		t.Fatalf("24h prev window: got %+v", v)
	}
}
