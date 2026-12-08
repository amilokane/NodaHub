package hub_test

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"reflect"
	"strings"
	"testing"

	"github.com/orbishub/orbishub/internal/model"
)

func TestConcurrentPartialUserUpdates(t *testing.T) {
	f := setup(t)
	f.login("first-password", 200)
	var original model.User
	f.request("POST", "/api/users", `{"username":"alice","traffic_limit":999,"reset_day":12,"remark":"keep","policy":{"mode":"filtered","tags":["blue"]}}`, 201, &original)
	path := fmt.Sprintf("/api/users/%d", original.ID)
	bodies := []string{`{"enabled":false}`, `{"traffic_limit":0}`, `{"expire_at":2000000000}`}
	start := make(chan struct{})
	errs := make(chan error, len(bodies))
	for _, data := range bodies {
		req, err := http.NewRequestWithContext(t.Context(), "PUT", f.url+path, strings.NewReader(data))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Authorization", "Bearer "+f.token)
		go func() {
			<-start
			res, err := f.client.Do(req)
			if err == nil {
				defer res.Body.Close()
				if res.StatusCode != 200 {
					msg, _ := io.ReadAll(res.Body)
					err = fmt.Errorf("PUT returned %d: %s", res.StatusCode, msg)
				}
			}
			errs <- err
		}()
	}
	close(start)
	for range bodies {
		if err := <-errs; err != nil {
			t.Fatal(err)
		}
	}
	var got model.User
	f.request("GET", path, "", 200, &got)
	if got.Enabled || got.TrafficLimit != 0 || got.ExpireAt != 2000000000 || got.ResetDay != 12 ||
		got.Remark != "keep" || got.Username != original.Username || got.UUID != original.UUID ||
		got.Password != original.Password || got.SubToken != original.SubToken || !reflect.DeepEqual(got.Policy, original.Policy) {
		t.Fatal("disjoint PUT requests lost a user field")
	}
	original.Remark = ""
	full, err := json.Marshal(original)
	if err != nil {
		t.Fatal(err)
	}
	f.request("PUT", path, string(full), 200, &got)
	if !got.Enabled || got.TrafficLimit != 999 || got.ExpireAt != 0 || got.Remark != "" || !reflect.DeepEqual(got.Policy, original.Policy) {
		t.Fatal("full user update did not restore submitted fields")
	}
}
