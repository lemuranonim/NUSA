package runtime

import (
	"encoding/json"
	"testing"
)

func TestPostgresArchitectureFarmHTTPIdentityAndOwnership(t *testing.T) {
	f := setup(t)
	ownerSubject := "26c72d65-f0c8-48d3-9079-8ece6c0ec78b"
	otherSubject := "693c3320-d5e6-47c8-a5ab-8aef82422537"
	owner := f.create(t, ownerSubject, "farm-owner-create", "Farm Owner")
	f.create(t, otherSubject, "farm-other-create", "Farm Other")
	call := func(method, path, token, key, origin, body string, status int) map[string]any {
		t.Helper()
		response := f.request(method, path, token, key, origin, body, nil)
		if response.Code != status {
			t.Fatal(method, path, response.Code, response.Body.String())
		}
		var envelope map[string]json.RawMessage
		must(t, json.Unmarshal(response.Body.Bytes(), &envelope))
		if status < 300 && envelope["meta"] == nil {
			t.Fatal("farm response lacks canonical envelope")
		}
		var data map[string]any
		if status < 300 {
			must(t, json.Unmarshal(envelope["data"], &data))
		}
		return data
	}
	const origin = "http://127.0.0.1:3000"
	ownerToken, otherToken := f.token(t, ownerSubject), f.token(t, otherSubject)
	call("GET", "/v1/life/farm", "", "", origin, "", 401)
	call("GET", "/v1/life/farm", ownerToken+"invalid", "", origin, "", 401)
	view := call("GET", "/v1/life/farm", ownerToken, "", origin, "", 200)
	if view["actor_id"] != owner {
		t.Fatal("wrong farm identity")
	}
	call("POST", "/v1/life/farm/leases", ownerToken, "blocked", "https://untrusted.invalid", `{}`, 403)
	lease := call("POST", "/v1/life/farm/leases", ownerToken, "lease-one", origin, `{}`, 200)
	plot := lease["plot_id"].(string)
	if call("POST", "/v1/life/farm/leases", ownerToken, "lease-one", origin, `{}`, 200)["plot_id"] != plot {
		t.Fatal("lease replay changed receipt")
	}
	call("POST", "/v1/life/farm/plant", otherToken, "foreign", origin, `{"plot_id":"`+plot+`"}`, 404)
	foreign := call("GET", "/v1/life/farm", otherToken, "", origin, "", 200)
	if len(foreign["plots"].([]any)) != 0 {
		t.Fatal("foreign farm exposed")
	}
	call("POST", "/v1/life/farm/plant", ownerToken, "spoof", origin, `{"plot_id":"`+plot+`","output_quantity":999}`, 400)
	if f.n(t, "SELECT count(*) FROM life.farm_leases WHERE actor_id=$1", owner) != 1 {
		t.Fatal("lease duplicated")
	}
}
