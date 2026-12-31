package dashboard

import (
	"encoding/json"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/saenel/ArtexFight/internal/report"
)

func TestWeeklyReadOnly(t *testing.T) {
	l := report.Open(t.TempDir(), report.Alerts{})
	e := report.Event{At: time.Now().UTC(), WaitMS: 123}
	e.ID, e.Step, e.Start = "abc", 1, true
	l.Add(e)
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
	if weekly.Overview.Diverted != 1 || weekly.Overview.WaitMS != 123 || len(weekly.Campaigns) != 1 || w.Header().Get("Cache-Control") != "no-store" {
		t.Fatal(w.Body.String())
	}
	w = httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("POST", "http://localhost:9090/settings", nil))
	if w.Code != 403 {
		t.Fatal(w.Code)
	}
}
