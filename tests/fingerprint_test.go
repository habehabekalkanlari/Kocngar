package tests

import (
	"net/http/httptest"
	"testing"

	"github.com/saenel/ArtexFight/internal/report"
)

func TestProxyRecordsAgentFingerprint(t *testing.T) {
	s, _ := setup(t)
	var ev report.Event
	s.Add = func(e report.Event) { ev = e }
	r := httptest.NewRequest("GET", "http://example.test/", nil)
	r.RemoteAddr = "192.0.2.10:1234"
	r.Header.Set("User-Agent", "OpenCode/0.5.0")
	r.Header.Set("X-OpenCode-Session", "abc")
	w := httptest.NewRecorder()
	s.ServeHTTP(w, r)
	if ev.Agent != "OpenCode" || ev.AgentScore < 80 || ev.AgentScore > 100 {
		t.Fatalf("proxy event agent = %q (%d), state=%s", ev.Agent, ev.AgentScore, ev.State)
	}
}
