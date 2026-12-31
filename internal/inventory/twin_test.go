package inventory

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func loadTestTwin(t *testing.T, data string) (*Twin, error) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "sensitive.json")
	if err := os.WriteFile(path, []byte(data), 0600); err != nil {
		t.Fatal(err)
	}
	return LoadTwin(path)
}

func TestTwinMatch(t *testing.T) {
	twin, err := loadTestTwin(t, `{"openapi":"3.1.0","paths":{
		"/private":{"get":{"example":"sensitive"},"post":{}},
		"/private/{secret}":{"get":{},"delete":{}},
		"/private/me":{"get":{}},
		"/{tenant}/public":{"post":{}}
	}}`)
	if err == nil {
		t.Fatal("accepted intersecting templates")
	}
	twin, err = loadTestTwin(t, `{"openapi":"3.1.0","paths":{
		"/private":{"get":{"example":"sensitive"},"post":{}},
		"/private/{secret}":{"get":{},"delete":{}},
		"/private/me":{"get":{}},
		"/private/{secret}/start":{"post":{}},
		"/{tenant}/public/end":{"post":{}}
	}}`)
	if err != nil || twin.Count() != 7 {
		t.Fatalf("count %d: %v", twin.Count(), err)
	}
	if data, err := json.Marshal(twin); err != nil || string(data) != "{}" {
		t.Fatal("exposed index")
	}
	for _, tc := range []struct{ method, path, want string }{
		{"GET", "/private", "collection"},
		{"POST", "/private", "action"},
		{"GET", "/private/sensitive", "item"},
		{"GET", "/private/me", "identity"},
		{"DELETE", "/private/me", ""},
		{"POST", "/private/123/start", "action"},
		{"POST", "/123/public/end", "action"},
		{"GET", "/private/", ""},
		{"GET", "/private/..", ""},
		{"GET", "/private/a%2Fb", ""},
		{"GET", "/private/" + strings.Repeat("a", 4096), ""},
		{"GET", "/private/123/other", ""},
	} {
		if kind, ok := twin.Match(tc.method, tc.path); kind != tc.want || ok != (tc.want != "") {
			t.Errorf("expected %q, got %q %v", tc.want, kind, ok)
		}
	}
}

func TestTwinMalformed(t *testing.T) {
	for _, paths := range []string{
		`null`, `{}`, `{"sensitive":{}}`, `{"/sensitive":{"get":null}}`,
		`{"/sensitive":{"get":{},"get":{}}}`,
		`{"/sensitive":{"get":{}},"/sensitive":{"post":{}}}`,
		`{"/sensitive":{"$ref":"https://sensitive.invalid"}}`,
		`{"/sensitive":{"get":{"$ref":"file:///sensitive"}}}`,
		`{"/sensitive/{id}":{"get":{}},"/sensitive/{other}":{"post":{}}}`,
		`{"/sensitive/{id}/{id}":{"get":{}}}`,
		`{"/sensitive/{}":{"get":{}}}`,
		`{"/sensitive/{id":{"get":{}}}`,
		`{"/sensitive":{"GET":{}}}`,
	} {
		twin, err := loadTestTwin(t, `{"openapi":"3.0.0","paths":`+paths+`}`)
		if twin != nil || err == nil || strings.Contains(err.Error(), "sensitive") {
			t.Fatalf("invalid document accepted or input disclosed: %v", err)
		}
	}
}
