package dashboard

import (
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/saenel/ArtexFight/internal/report"
)

func TestDashboardCampaignPhaseBadge(t *testing.T) {
	l := report.Open(t.TempDir(), report.Alerts{})
	base := time.Now().UTC().Add(-time.Hour)
	add := func(route string, signals []string, at time.Time) {
		e := report.Event{At: at}
		e.ID, e.Step, e.State, e.Route, e.Signals = "abc", 1, "decoy", route, signals
		l.Add(e)
	}
	add("login", []string{"auth_failures"}, base)
	add("approval", nil, base.Add(time.Second))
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
	if got := weekly.Campaigns["abc"].Phase; got != "İçeride" {
		t.Fatalf("weekly campaign phase = %q, want İçeride", got)
	}

	w = httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("GET", "http://localhost:9090/", nil))
	body := w.Body.String()
	for _, want := range []string{"Keşif", "Sömürü", "İçeride", "phaseText", "t.Phase", "phase"} {
		if !strings.Contains(body, want) {
			t.Fatalf("dashboard missing phase badge piece %q", want)
		}
	}
	w = httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("GET", "http://localhost:9090/report?id=abc", nil))
	if !strings.Contains(w.Body.String(), "Faz: İçeride") {
		t.Fatalf("campaign detail missing phase: %s", w.Body.String())
	}
}
