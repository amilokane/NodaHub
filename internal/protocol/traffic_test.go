package protocol

import (
	"encoding/json"
	"testing"
)

func TestTrafficIdentityWireCompatibility(t *testing.T) {
	for _, tc := range []struct {
		json string
		id   int64
		name string
	}{
		{`{"user_id":"23","upload":7}`, 0, "23"},
		{`{"user_identifier":"old","user_id":"","upload":7}`, 0, "old"},
		{`{"user_id":0,"username":"old","upload":7}`, 0, "old"},
		{`{"user_id":23,"user_identifier":"old","upload":7}`, 23, "old"},
		{`{"upload":7}`, 0, ""},
	} {
		var got TrafficReportPayload
		if err := json.Unmarshal([]byte(tc.json), &got); err != nil || got.UserID != tc.id || got.UserIdentifier != tc.name || got.Upload != 7 {
			t.Errorf("%s: got %+v, err %v", tc.json, got, err)
		}
	}
}

func TestKickKeepsLegacyWireType(t *testing.T) {
	raw, err := json.Marshal(KickUserPayload{UserID: 23, Username: "23", Identifiers: []string{"23"}})
	if err != nil {
		t.Fatal(err)
	}
	var old struct {
		UserID      string   `json:"user_id"`
		Identifiers []string `json:"identifiers"`
	}
	if err := json.Unmarshal(raw, &old); err != nil || old.UserID != "23" || len(old.Identifiers) != 1 || old.Identifiers[0] != "23" {
		t.Fatalf("legacy agent cannot read kick %s: %v", raw, err)
	}
	var next KickUserPayload
	if err := json.Unmarshal(raw, &next); err != nil || next.UserID != 23 || next.Username != old.UserID {
		t.Fatalf("agent lost kick target in %s: %v", raw, err)
	}
}
