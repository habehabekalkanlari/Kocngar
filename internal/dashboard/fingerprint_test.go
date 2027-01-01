package dashboard

import (
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/saenel/ArtexFight/internal/report"
)

func TestDashboardAgentBadge(t *testing.T) {
	l := report.Open(t.TempDir(), report.Alerts{})
	base := time.Now().UTC().Add(-time.Hour)
	add := func(id, agent string, score int) {
		e := report.Event{At: base}
		e.ID, e.Step, e.State, e.Agent, e.AgentScore = id, 1, "decoy", agent, score
		l.Add(e)
	}
	add("high", "OpenCode", 80)
	add("low", "curl", 40)
	add("edge", "Codex", 50)
	l.Close()
	h := New(l, nil, map[string]string{"mode": "observe"})

	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("GET", "http://localhost:9090/weekly", nil))
	var weekly struct {
		report.Summary
		Overview report.Overview
	}
	if err := json.Unmarshal(w.Body.Bytes(), &weekly); err != nil {
		t.Fatal(err)
	}
	if c := weekly.Campaigns["high"]; c == nil || c.Agent != "OpenCode" || c.AgentScore != 80 {
		t.Fatalf("weekly agent = %+v", c)
	}
	if c := weekly.Campaigns["low"]; c == nil || c.Agent != "curl" || c.AgentScore != 40 {
		t.Fatalf("weekly low agent = %+v", c)
	}

	w = httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("GET", "http://localhost:9090/", nil))
	body := w.Body.String()
	for _, want := range []string{"Muhtemel ajan: ", "t.Agent", "t.AgentScore", ">=50"} {
		if !strings.Contains(body, want) {
			t.Fatalf("dashboard missing agent badge piece %q", want)
		}
	}
}
