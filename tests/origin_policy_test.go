package tests

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/saenel/ArtexFight/internal/engine"
	"github.com/saenel/ArtexFight/internal/inventory"
	"github.com/saenel/ArtexFight/internal/originpolicy"
)

func TestOriginBoundary(t *testing.T) {
	s, _ := setup(t)
	p, err := originpolicy.New(originpolicy.Config{Enabled: true})
	if err != nil {
		t.Fatal(err)
	}
	s.Policy = p.Check
	s.Trusted = []netip.Prefix{netip.MustParsePrefix("192.0.2.8/32")}
	s.Allow = []netip.Prefix{netip.MustParsePrefix("192.0.2.10/32")}
	s.Origin = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("AF-Authorized") != "" {
			t.Error("attestation forwarded")
		}
		w.WriteHeader(204)
	})
	for _, tc := range []struct {
		mode, peer string
		headers    []string
		want       int
	}{
		{"observe", "192.0.2.10", nil, 204},
		{"decoy", "192.0.2.10", []string{"1"}, 403},
		{"decoy", "192.0.2.9", []string{"1"}, 403},
		{"decoy", "192.0.2.8", []string{"1", "0"}, 403},
		{"decoy", "192.0.2.8", []string{"1"}, 204},
	} {
		s.Engine.Mode = tc.mode
		r := httptest.NewRequest("GET", "/private/account", nil)
		r.RemoteAddr = tc.peer + ":1234"
		r.Header.Set("X-Real-IP", "192.0.2.10")
		for _, v := range tc.headers {
			r.Header.Add("AF-Authorized", v)
		}
		w := httptest.NewRecorder()
		s.ServeHTTP(w, r)
		if w.Code != tc.want {
			t.Fatal(tc, w.Code)
		}
	}
}

func TestCacheBoundary(t *testing.T) {
	s, _ := setup(t)
	s.Origin = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Add("Cache-Control", "public, max-age=3600")
		w.Header().Set("CDN-Cache-Control", "public")
		w.Header().Set("Surrogate-Control", "max-age=3600")
		w.WriteHeader(200)
	})
	if hit(s, "/", "Browser").Header().Get("CDN-Cache-Control") != "public" {
		t.Fatal("clean caching lost")
	}
	for _, path := range []string{"/", "/.env", "/.git/HEAD"} {
		h := hit(s, path, "ARTEX").Header()
		if h.Get("Cache-Control") != "private, no-store" || len(h.Values("Cache-Control")) != 1 || h.Get("CDN-Cache-Control")+h.Get("Surrogate-Control") != "" {
			t.Fatal(h)
		}
	}
}

func TestIsolationBeforeAdmission(t *testing.T) {
	s, _ := setup(t)
	// Pause between the initial observe decision and final origin admission.
	s.Policy = func(d engine.Decision, path string, _ bool, _ time.Time) (int, string) {
		if path == "/checkout" {
			hit(s, "/.git/HEAD", "ARTEX")
			hit(s, "/.env", "ARTEX")
		}
		return 0, ""
	}
	s.Origin = http.HandlerFunc(func(http.ResponseWriter, *http.Request) { t.Fatal("stale decision forwarded") })
	r := httptest.NewRequest("POST", "/checkout", nil)
	r.Header.Set("User-Agent", "ARTEX")
	w := httptest.NewRecorder()
	s.ServeHTTP(w, r)
	if w.Code != 202 || !strings.Contains(w.Body.String(), "operation_id") {
		t.Fatal(w.Code, w.Body)
	}
}

func TestTwinIsolation(t *testing.T) {
	file := filepath.Join(t.TempDir(), "routes.json")
	if err := os.WriteFile(file, []byte(`{"openapi":"3.0.1","paths":{"/confidential-team/{id}":{"get":{"summary":"internal example"}}}}`), 0600); err != nil {
		t.Fatal(err)
	}
	twin, err := inventory.LoadTwin(file)
	if err != nil {
		t.Fatal(err)
	}
	s, _ := setup(t)
	s.Twin = twin.Match
	const path = "/confidential-team/real-user"
	if hit(s, path, "Browser").Body.String() != "private-origin" {
		t.Fatal("clean route changed")
	}
	hit(s, "/.git/HEAD", "ARTEX")
	hit(s, "/.env", "ARTEX")
	r := httptest.NewRequest("PATCH", path, nil)
	r.Header.Set("User-Agent", "ARTEX")
	s.ServeHTTP(httptest.NewRecorder(), r)
	w := hit(s, path, "ARTEX")
	var data struct {
		Kind     string
		Revision int
	}
	if json.Unmarshal(w.Body.Bytes(), &data) != nil || data.Kind != "item" || data.Revision != 1 {
		t.Fatal(w.Body)
	}
	for _, secret := range []string{"confidential-team", "real-user", "internal example", "private-origin"} {
		if strings.Contains(w.Body.String(), secret) {
			t.Fatal("structure leaked")
		}
	}
}
