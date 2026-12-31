package decoy

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestTwinRelationships(t *testing.T) {
	key := []byte("twin-test-key")
	var v View
	v.ID, v.Step, v.Page = strings.Repeat("a", 24), 1, lastPage+1
	v.Profile, v.Route = "custom", "api"
	const probe = "private.test"
	v.Fiction, v.Theme, v.Source = probe, probe, probe
	read := func(kind string) object {
		t.Helper()
		v.Twin = kind
		r := Render(key, v)
		var d object
		if r.Code != 200 || checkResponse(r, []string{probe}) != nil ||
			json.Unmarshal([]byte(r.Body), &d) != nil || d["kind"] != kind ||
			d["page"] != float64(lastPage) || d["revision"] != float64(v.Revision) {
			t.Fatalf("invalid %s response", kind)
		}
		return d
	}
	rows := read("collection")["items"].([]any)
	if len(rows) != pageSize || read("action")["action"].(object)["state"] != "idle" {
		t.Fatal("invalid initial state")
	}
	v.Revision = 4
	item := read("item")["item"].(object)
	owner := read("identity")["identity"].(object)["id"]
	action := read("action")["action"].(object)
	if item["id"] != rows[0].(object)["id"] || item["owner_id"] != owner ||
		action["target"] != item["id"] || action["state"] != "review_required" || action["attempts"] != float64(4) {
		t.Fatal("inconsistent twin relationships")
	}
	for _, ref := range []any{owner, item["id"], action["id"]} {
		if !strings.HasPrefix(Source(key, ref.(string)), v.ID+"_twin") || Source(nil, ref.(string)) != "" {
			t.Fatal("invalid signed reference")
		}
	}
	v.ID = strings.Repeat("b", 24)
	if read("identity")["identity"].(object)["id"] == owner {
		t.Fatal("shared twin identity")
	}
}

func TestTwinFallback(t *testing.T) {
	for _, v := range []View{
		{}, {Twin: "USER"}, {Twin: "item", Head: true}, {Twin: "collection", Post: true},
		{Twin: "action", Mutation: "auth"}, {Twin: "identity", Verb: "PUT"},
	} {
		v.ID = strings.Repeat("a", 24)
		if _, ok := twinResponse(nil, v); ok {
			t.Fatal("unexpected twin response")
		}
	}
}
