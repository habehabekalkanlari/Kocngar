package inventory

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func inspectJSON(t *testing.T, data string) (Summary, error) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "private.json")
	if err := os.WriteFile(path, []byte(data), 0600); err != nil {
		t.Fatal(err)
	}
	return Inspect(path)
}

func TestInspect(t *testing.T) {
	const spec = `{"openapi":"3.0.3","security":[{"secret":[]}],"paths":{
		"/orders/{id}":{"get":{},"post":{"security":[]}},
		"/private":{"delete":{},"head":{"security":[{},{"secret":["scope"]}]}}
	},"components":{"schemas":{"example":{"$ref":"https://example.invalid/schema"}}}}`
	s, err := inspectJSON(t, spec)
	if err != nil || s.Endpoints != 4 || s.Read != 2 || s.Write != 2 ||
		s.Public != 2 || s.Auth != 2 || len(s.Digest) != 64 {
		t.Fatalf("%+v: %v", s, err)
	}
	data, err := json.Marshal(s)
	if err != nil || strings.ContainsAny(string(data), "/") || strings.Contains(string(data), "secret") {
		t.Fatalf("unexpected output: %s (%v)", data, err)
	}
	const equivalent = `{"openapi":"3.1.0","paths":{
		"/private":{"head":{},"delete":{"security":[{"other":[]}]}},
		"/orders/{key}":{"post":{},"get":{"description":"new","security":[{"other":[]}]}}
	}}`
	if other, err := inspectJSON(t, equivalent); err != nil || other != s {
		t.Fatalf("equivalent inventory: %+v (%v)", other, err)
	}
	if other, err := inspectJSON(t, strings.Replace(spec, "orders", "items", 1)); err != nil || other.Digest == s.Digest {
		t.Fatalf("route change: %+v (%v)", other, err)
	}
}

func TestMalformed(t *testing.T) {
	for _, input := range []string{
		`{`, `{"openapi":"2.0.0","paths":{}}`, `{"openapi":"3.0.0","paths":null}`,
		`{"openapi":"3.1.0","paths":{"/private":{"get":null}}}`,
		`{"openapi":"3.1.0","paths":{"/private":{"$ref":"file:///private"}}}`,
		`{"openapi":"3.1.0","paths":{"/private":{"get":{"security":[null]}}}}`,
		`{"openapi":"3.1.0","paths":{},"security":[{"private":null}]}`,
	} {
		if s, err := inspectJSON(t, input); err == nil || s != (Summary{}) || strings.Contains(err.Error(), "private") {
			t.Errorf("unexpected result: %+v (%v)", s, err)
		}
	}
}

func TestLimits(t *testing.T) {
	if _, err := inspectJSON(t, strings.Repeat(" ", maxBytes+1)); err != errLimit {
		t.Fatalf("file limit: %v", err)
	}
	var b strings.Builder
	b.WriteString(`{"openapi":"3.0.1","paths":{"/":{"get":{}}`)
	for i := range maxEndpoints {
		fmt.Fprintf(&b, `,"/%d":{"get":{}}`, i)
	}
	b.WriteString(`}}`)
	if s, err := inspectJSON(t, b.String()); err != errLimit || s != (Summary{}) {
		t.Fatalf("endpoint limit: %+v (%v)", s, err)
	}
}
