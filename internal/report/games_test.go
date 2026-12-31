package report_test

import (
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/saenel/ArtexFight/internal/dashboard"
	"github.com/saenel/ArtexFight/internal/games"
	"github.com/saenel/ArtexFight/internal/report"
)

func TestEndlessGamesReports(t *testing.T) {
	l := report.Open(t.TempDir(), report.Alerts{})
	base := time.Now().UTC().Add(-time.Hour)
	add := func(id string, seconds int, frame *games.Frame) {
		e := report.Event{At: base.Add(time.Duration(seconds) * time.Second), WaitMS: 750}
		e.ID, e.Step, e.Game = id, 1, frame
		l.Add(e)
	}
	add("a", 3, &games.Frame{Level: 5, Kind: "time_gate", Tool: "python", Outcome: "solved", Solved: 5, Changed: true, Action: "submit"})
	add("a", 1, &games.Frame{Level: 5, Kind: "time_gate", Tool: "curl", Outcome: "early", Solved: 4, Canary: true})
	add("a", 2, &games.Frame{Level: 5, Kind: "time_gate", Tool: "curl", Outcome: "retry", Solved: 4, Hint: true})
	add("a", 4, &games.Frame{Level: 6, Kind: "lookup", Tool: "python", Outcome: "clue", Solved: 5})
	add("a", 30, nil)
	add("b", 9, &games.Frame{Level: 1, Kind: "time_gate", Tool: "curl", Outcome: "solved", Solved: 1})
	add("b", 11, &games.Frame{Level: 1, Outcome: "maintenance", Stop: "levels", Solved: 1})
	add("plain", 45, nil)
	l.Close()

	h := dashboard.New(l, nil, nil)
	get := func(path string) string {
		t.Helper()
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("GET", "http://localhost:9090"+path, nil))
		if w.Code != 200 {
			t.Fatalf("%s: %d", path, w.Code)
		}
		return w.Body.String()
	}
	var weekly struct {
		report.Summary
		Overview report.Overview
	}
	if err := json.Unmarshal([]byte(get("/weekly")), &weekly); err != nil {
		t.Fatal(err)
	}
	a := weekly.Campaigns["a"].Games
	if a == nil || a.Attempts != 3 || a.Solved != 1 || a.MaxLevel != 6 || a.SpanMS != 3000 || a.WaitMS != 3000 || a.StrategyChanges != 1 || a.CanaryTouches != 1 || a.Hints != 1 {
		t.Fatalf("campaign: %+v", a)
	}
	all := weekly.Overview.Games
	if all == nil || all.SpanMS != 10000 || all.WaitMS != 4500 || all.Stops["levels"] != 1 || all.Solved != 2 || len(all.ByKind) != 2 {
		t.Fatalf("weekly: %+v", all)
	}
	if k := all.ByKind["time_gate"]; k == nil || k.Solved != 2 || k.Attempts != 4 || k.Tools["curl"] != 3 || k.Outcomes["early"] != 1 || k.SpanMS != 8000 {
		t.Fatalf("kind: %+v", k)
	}
	var events []report.Event
	if err := json.Unmarshal([]byte(get("/timeline?id=a")), &events); err != nil || len(events) != 5 || events[0].Game == nil || !events[0].Game.Canary || events[4].Game != nil {
		t.Fatalf("timeline: %+v (%v)", events, err)
	}
	if text := get("/report"); !strings.Contains(text, "Endless Games: 6 requests, 4 attempts, 2 solved") || !strings.Contains(text, "First-to-last span: 10s. Summed wait: 4.5s") {
		t.Fatal(text)
	}
	if text := get("/report?id=a"); !strings.Contains(text, "game=time_gate level=5") || !strings.Contains(text, "outcome=solved solved_total=5") {
		t.Fatal(text)
	}
	if strings.Contains(get("/weekly?id=plain"), `"Games"`) || strings.Contains(get("/report?id=plain"), "Endless Games") {
		t.Fatal("unexpected game metrics for plain campaign")
	}
}
