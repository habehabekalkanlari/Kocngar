package tests

import (
	"net/http/httptest"
	"testing"

	"github.com/saenel/ArtexFight/internal/report"
)

// Every recorded event carries the size of the body the client received.
// Pass-through replies are measured on the way out; rendered decoy pages
// are known before delivery.
func TestProxyRecordsBodySize(t *testing.T) {
	s, _ := setup(t)
	var ev report.Event
	s.Add = func(e report.Event) { ev = e }
	check := func(name string, w *httptest.ResponseRecorder) {
		t.Helper()
		if ev.BodySize == 0 || ev.BodySize != w.Body.Len() {
			t.Fatalf("%s: recorded body size %d, delivered %d (state %s)", name, ev.BodySize, w.Body.Len(), ev.State)
		}
	}
	check("observe", hit(s, "/", "Browser"))
	check("observe", hit(s, "/robots.txt", "ARTEX"))
	hit(s, "/sitemap.xml", "ARTEX")
	challenge := hit(s, "/openapi.json", "ARTEX")
	if ev.State != "challenge" {
		t.Fatalf("expected challenge, got %s", ev.State)
	}
	check("challenge", challenge)
	changed := httptest.NewRequest("GET", "/.git/HEAD", nil)
	changed.Header.Set("User-Agent", "second worker")
	changed.AddCookie(challenge.Result().Cookies()[0])
	out := httptest.NewRecorder()
	s.ServeHTTP(out, changed)
	if ev.Step < 1 {
		t.Fatalf("expected a diversion, got step %d (state %s)", ev.Step, ev.State)
	}
	check("diverted", out)
}
