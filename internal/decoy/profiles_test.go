package decoy

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
)

func TestProfileResponse(t *testing.T) {
	key := []byte("profile-test-key")
	for _, tc := range []struct{ profile, collection, parents, ref, field string }{
		{"wordpress", "posts", "authors", "author", "title"},
		{"ecommerce", "orders", "customers", "customer_id", "total_cents"},
		{"saas", "projects", "workspaces", "workspace_id", "seats"},
		{"rest", "resources", "accounts", "account_id", "type"},
		{"graphql", "issues", "teams", "teamId", "__typename"},
		{"enterprise", "employees", "departments", "department_id", "email"},
		{"cloud", "instances", "networks", "network_id", "region"},
		{"custom", "records", "groups", "group_id", "label"},
	} {
		t.Run(tc.profile, func(t *testing.T) {
			var v View
			v.ID, v.Step, v.Profile = strings.Repeat("a", 24), 1, tc.profile
			v.Fiction, v.Theme, v.Source = "<script>private.test</script>", "private.test", "private.test"
			if !ValidProfile(v.Profile) {
				t.Fatal("profile rejected")
			}
			read := func(route string, page, want int) ([]any, string) {
				t.Helper()
				v.Route, v.Page = route, page
				r, ok := profileResponse(key, v)
				var d object
				if !ok || r.Code != 200 || r.Type != "application/json" || json.Unmarshal([]byte(r.Body), &d) != nil {
					t.Fatal("expected JSON response")
				}
				if strings.Contains(r.Body, "private.test") || strings.Contains(r.Body, "<script") ||
					!strings.HasPrefix(Source(key, r.Body), v.ID+"_") {
					t.Fatal("unsafe content or missing campaign signature")
				}
				if d["page"] != float64(want) || (d["prev"] != nil) != (want > 0) || (d["next"] != nil) != (want < lastPage) {
					t.Fatal("invalid page bounds")
				}
				action := d["actions"].([]any)[0].(object)
				if d["revision"] != float64(v.Revision) || (action["state"] == "review_required") != (v.Revision > 0) ||
					Source(key, action["id"].(string)) == "" {
					t.Fatal("invalid review state")
				}
				if tc.profile == "graphql" {
					d = d["data"].(object)
					d[tc.collection] = d[tc.collection].(object)["nodes"]
				}
				parents, rows := d[tc.parents].([]any), d[tc.collection].([]any)
				if len(rows) != pageSize || action["target"] != rows[0].(object)["id"] {
					t.Fatal("invalid page or review target")
				}
				for _, item := range rows {
					row := item.(object)
					if !slices.Contains(parents, row[tc.ref]) || row[tc.field] == nil ||
						Source(key, row[tc.ref].(string)) == "" || Source(key, row["id"].(string)) == "" {
						t.Fatal("missing relationship or profile field")
					}
				}
				return parents, rows[0].(object)["id"].(string)
			}
			parents, first := read("api", -1, 0)
			v.Step, v.Verb, v.Revision = 7, "GET", 3
			admin, same := read("admin", 0, 0)
			last, other := read("other", int(^uint(0)>>1), lastPage)
			if !slices.Equal(parents, admin) || !slices.Equal(parents, last) || first != same || first == other {
				t.Fatal("inconsistent campaign records")
			}
			v.ID = strings.Repeat("b", 24)
			different, _ := read("api", 0, 0)
			if slices.Equal(parents, different) {
				t.Fatal("shared campaign identities")
			}
		})
	}
}

func TestProfileFallback(t *testing.T) {
	if !ValidProfile("") || ValidProfile("REST") || ValidProfile(" rest") {
		t.Fatal("invalid profile validation")
	}
	var v View
	v.ID = strings.Repeat("a", 24)
	for _, tc := range []struct{ profile, route, verb string }{
		{"", "api", ""}, {"unknown", "api", ""}, {"rest", "repo", ""},
		{"rest", "api", "PUT"}, {"rest", "admin", "POST"}, {"rest", "other", "HEAD"},
	} {
		v.Profile, v.Route, v.Verb = tc.profile, tc.route, tc.verb
		if _, ok := profileResponse(nil, v); ok {
			t.Errorf("unexpected response for %v", tc)
		}
	}
}
